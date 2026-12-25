package ledger

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	day      = 24 * time.Hour
	reserve  = 1 << 20
	none     = 0
	one      = 1
	two      = 2
	three    = 3
	farSeq   = 9
	few      = 9
	halfLine = 50
	junkSize = 5000
	longName = 300

	nameA     = "a"
	nameB     = "b"
	nameC     = "c"
	nameD     = "d"
	nameF     = "f"
	nameZ     = "z"
	otherHash = "x"

	newline  = "\n"
	headFile = "HEAD"
	segments = "segments/2026/12"
	plain20  = segments + "/2026-12-20.jsonl"
	plain21  = segments + "/2026-12-21.jsonl"
	plain22  = segments + "/2026-12-22.jsonl"
	gzip20   = plain20 + ".gz"
	gzip21   = plain21 + ".gz"
	meta20   = segments + "/2026-12-20.manifest.json"
	meta21   = segments + "/2026-12-21.manifest.json"
)

var start = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func open(t *testing.T, dir string, opts ledger.Options) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeLedger(t, l) })
	return l
}

func closeLedger(t *testing.T, l *ledger.Ledger) {
	t.Helper()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

func named(name string) model.Entry {
	return model.Entry{Type: model.EntryGap, Gap: &model.Gap{Kind: model.GapObject, Name: name}}
}

func add(t *testing.T, l *ledger.Ledger, at time.Time, names ...string) []uint64 {
	t.Helper()
	entries := make([]model.Entry, len(names))
	for i, name := range names {
		entries[i] = named(name)
	}
	seqs, err := l.Append(at, entries)
	if err != nil {
		t.Fatal(err)
	}
	return seqs
}

func scan(t *testing.T, l *ledger.Ledger, from uint64) []model.Entry {
	t.Helper()
	var all []model.Entry
	err := l.Scan(from, func(e model.Entry) error {
		all = append(all, e)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// wantChain checks that the chain verifies, runs without a hole up to HEAD, and holds these names in order.
func wantChain(t *testing.T, l *ledger.Ledger, names ...string) []model.Entry {
	t.Helper()
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
	all := wantNames(t, l, names...)
	for i, e := range all {
		if e.Seq != all[none].Seq+uint64(i) {
			t.Fatalf("entry %d follows %d", e.Seq, all[i-one].Seq)
		}
	}
	if seq, _ := l.Head(); len(all) > none && all[len(all)-one].Seq != seq {
		t.Fatalf("the last entry is %d, HEAD says %d", all[len(all)-one].Seq, seq)
	}
	return all
}

func wantNames(t *testing.T, l *ledger.Ledger, names ...string) []model.Entry {
	t.Helper()
	all := scan(t, l, none)
	var got []string
	for _, e := range all {
		if e.Gap != nil && e.Gap.Kind == model.GapObject {
			got = append(got, e.Gap.Name)
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(names) {
		t.Fatalf("names = %v, want %v", got, names)
	}
	return all
}

func damagesOf(t *testing.T, l *ledger.Ledger) []model.Damage {
	t.Helper()
	var got []model.Damage
	for _, e := range scan(t, l, none) {
		if e.Damage != nil {
			if e.Gap == nil || e.Gap.Kind != model.GapDamaged || !e.Gap.Start.Equal(e.Damage.Start) || e.Gap.End.IsZero() {
				t.Errorf("the gap of %+v is %+v", *e.Damage, e.Gap)
			}
			got = append(got, *e.Damage)
		}
	}
	return got
}

// wantDamaged opens a damaged ledger: one gap records it, these names are still there, and it goes on, now and after a restart.
func wantDamaged(t *testing.T, dir string, names ...string) model.Damage {
	t.Helper()
	var damages []model.Damage
	for i := range two {
		l := open(t, dir, ledger.Options{})
		wantNames(t, l, names...)
		if err := l.Verify(); !errors.Is(err, ledger.ErrBroken) || !errors.Is(err, ledger.ErrRecorded) {
			t.Fatalf("Verify = %v, want damage that is recorded", err)
		}
		if damages = damagesOf(t, l); len(damages) != one {
			t.Fatalf("%d damage entries, want one", len(damages))
		}
		next := nameZ + strconv.Itoa(i)
		add(t, l, time.Now(), next)
		names = slices.Concat(names, []string{next})
		wantNames(t, l, names...)
		closeLedger(t, l)
	}
	return damages[none]
}

func ofType(all []model.Entry, kind string) []model.Entry {
	var got []model.Entry
	for _, e := range all {
		if e.Type == kind {
			got = append(got, e)
		}
	}
	return got
}

func read(t *testing.T, dir, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, name)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func write(t *testing.T, dir, name string, raw []byte) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, durable.FileMode); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func clone(t *testing.T, dir string) string {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	return to
}

func unzip(t *testing.T, raw []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func zip(t *testing.T, text []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	_, err := zw.Write(text)
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// line builds a valid entry by the documented format, apart from the code under test.
func line(t *testing.T, prev string, e model.Entry) string {
	t.Helper()
	body, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(prev + newline + string(body)))
	return hex.EncodeToString(sum[:]) + " " + string(body) + newline
}

func headJSON(seq uint64, hash string) []byte {
	return fmt.Appendf(nil, `{"seq":%d,"hash":%q}`, seq, hash)
}
