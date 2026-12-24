package harness

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

const (
	FormPlain  = "plain text"
	FormBase64 = "base64"
	FormHex    = "hex"
	FormJSON   = "escaped JSON"

	none       = 0
	byteBits   = 8
	base64Bits = 6
	base64Unit = 3
	encodings  = 2
	escapings  = 4
	gzipMagic  = "\x1f\x8b"
)

func Find(where string, data []byte, markers ...string) []Leak {
	var leaks []Leak
	for _, marker := range markers {
		for _, form := range []string{FormPlain, FormBase64, FormHex, FormJSON} {
			found := func(text string) bool { return bytes.Contains(data, []byte(text)) }
			if slices.ContainsFunc(written(marker, form), found) {
				leaks = append(leaks, Leak{Marker: marker, Form: form, Where: where})
			}
		}
	}
	return leaks
}

// FindInDir searches the file names too: a store can name a file after what it holds.
func FindInDir(t testing.TB, dir string, markers ...string) []Leak {
	t.Helper()
	var leaks []Leak
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		leaks = append(leaks, Find("name of "+name, []byte(name), markers...)...)
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if data, err = unpacked(data); err != nil {
			return fmt.Errorf("unpack %s: %w", name, err)
		}
		leaks = append(leaks, Find(name, data, markers...)...)
		return nil
	})
	if err != nil {
		t.Fatalf("search %s: %v", dir, err)
	}
	return leaks
}

// A file cut off by a stop is still searched as far as it goes.
func unpacked(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte(gzipMagic)) {
		return data, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	text, err := io.ReadAll(reader)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	return text, err
}

func FindInStream(t testing.TB, client *redis.Client, stream string, markers ...string) []Leak {
	t.Helper()
	entries, err := client.XRange(t.Context(), stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("read stream %s: %v", stream, err)
	}
	var leaks []Leak
	for _, entry := range entries {
		where := stream + " " + entry.ID
		for field, value := range entry.Values {
			text, ok := value.(string)
			if !ok {
				t.Fatalf("%s: field %s is a %T", where, field, value)
			}
			leaks = append(leaks, Find(where, []byte(field), markers...)...)
			leaks = append(leaks, Find(where, []byte(text), markers...)...)
		}
	}
	return leaks
}

func written(marker, form string) []string {
	switch form {
	case FormBase64:
		return inBase64(marker)
	case FormHex:
		text := hex.EncodeToString([]byte(marker))
		return []string{text, strings.ToUpper(text)}
	case FormJSON:
		return inJSON(marker)
	default:
		return []string{marker}
	}
}

// A marker inside a longer text can start at any of three places in a base64 group. The characters it shares with its
// neighbors are left out.
func inBase64(marker string) []string {
	texts := make([]string, none, base64Unit*encodings)
	for lead := range base64Unit {
		padded := append(make([]byte, lead), marker...)
		first := base64.RawStdEncoding.EncodedLen(lead)
		last := len(padded) * byteBits / base64Bits
		for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			texts = append(texts, encoding.EncodeToString(padded)[first:last])
		}
	}
	return texts
}

// JSON inside JSON is escaped twice. A marker that needs no escaping is plain text, not a second leak.
func inJSON(marker string) []string {
	texts := make([]string, none, escapings)
	for _, html := range []bool{true, false} {
		once := escaped(marker, html)
		texts = append(texts, once, escaped(once, html))
	}
	return slices.DeleteFunc(texts, func(text string) bool { return text == marker })
}

func escaped(text string, html bool) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(html)
	_ = encoder.Encode(text) // a string always encodes
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(out.String()), `"`), `"`)
}
