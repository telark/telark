package harness_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
)

const (
	marker  = `leak-7Qz?>~"<&` + "\n" + `\end`
	absent  = "never-planted-5Xw"
	private = 0o600
)

type planted struct {
	name, form, text string
}

func plants(t *testing.T) []planted {
	t.Helper()
	once, err := json.Marshal("a" + marker + "b")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := json.Marshal(string(once))
	if err != nil {
		t.Fatal(err)
	}
	leads, tails := []string{"", "a", "ab", "abc"}, []string{"", "y", "yz"}
	out := slices.Grow([]planted{
		{"plain", harness.FormPlain, "a" + marker + "b"},
		{"hex", harness.FormHex, hex.EncodeToString([]byte("a" + marker + "b"))},
		{"upper hex", harness.FormHex, strings.ToUpper(hex.EncodeToString([]byte(marker)))},
		{"json", harness.FormJSON, string(once)},
		{"json in json", harness.FormJSON, string(twice)},
	}, 2*len(leads)*len(tails))
	for _, lead := range leads {
		for _, tail := range tails {
			text := []byte(lead + marker + tail)
			out = append(out,
				planted{"base64 " + lead + "+" + tail, harness.FormBase64, base64.StdEncoding.EncodeToString(text)},
				planted{"url base64 " + lead + "+" + tail, harness.FormBase64, base64.RawURLEncoding.EncodeToString(text)},
			)
		}
	}
	return out
}

func check(t *testing.T, got []harness.Leak, form, where string) {
	t.Helper()
	if want := []harness.Leak{{Marker: marker, Form: form, Where: where}}; !slices.Equal(got, want) {
		t.Errorf("leaks = %+v, want %+v", got, want)
	}
}

func TestFindsAPlantedMarkerInEveryFormAndPlace(t *testing.T) {
	for _, plant := range plants(t) {
		t.Run(plant.name, func(t *testing.T) {
			check(t, harness.Find("log", []byte("before "+plant.text+" after"), absent, marker), plant.form, "log")

			dir := t.TempDir()
			file := filepath.Join("ledger", "segment")
			if err := os.Mkdir(filepath.Join(dir, "ledger"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, file), []byte("\x00\xff"+plant.text+"\x00"), private); err != nil {
				t.Fatal(err)
			}
			check(t, harness.FindInDir(t, dir, absent, marker), plant.form, file)

			client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			t.Cleanup(func() { _ = client.Close() })
			entry := &redis.XAddArgs{Stream: releases.Stream, ID: "7-1", Values: []string{releases.FieldRec, plant.text}}
			if err := client.XAdd(t.Context(), entry).Err(); err != nil {
				t.Fatal(err)
			}
			check(t, harness.FindInStream(t, client, releases.Stream, absent, marker), plant.form, releases.Stream+" 7-1")
		})
	}
}

func TestFindsAMarkerInAGzipFile(t *testing.T) {
	var whole bytes.Buffer
	writer := gzip.NewWriter(&whole)
	if _, err := writer.Write([]byte(strings.Repeat("a line before\n", 1000) + marker)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	cut := bytes.Clone(whole.Bytes())
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"whole.gz": whole.Bytes(), "cut.gz": cut} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), data, private); err != nil {
				t.Fatal(err)
			}
			check(t, harness.FindInDir(t, dir, absent, marker), harness.FormPlain, name)
		})
	}
}

func TestFindsAMarkerInAFileName(t *testing.T) {
	const name = "leak-3Kd"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), nil, private); err != nil {
		t.Fatal(err)
	}
	want := []harness.Leak{{Marker: name, Form: harness.FormPlain, Where: "name of " + name}}
	if got := harness.FindInDir(t, dir, absent, name); !slices.Equal(got, want) {
		t.Errorf("leaks = %+v, want %+v", got, want)
	}
}
