package values

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

const (
	day       = 24 * time.Hour
	maxValue  = 4 << 10
	newline   = "\n"
	firstFile = "2026-12-20.jsonl"
)

var start = time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC)

func open(t *testing.T, dir string) *values.Store {
	t.Helper()
	s, err := values.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func reopen(t *testing.T, s *values.Store, dir string) *values.Store {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return open(t, dir)
}

func put(t *testing.T, s *values.Store, at time.Time, data ...string) []releases.Value {
	t.Helper()
	vals := make([]releases.Value, len(data))
	for i, d := range data {
		vals[i] = releases.NewValue(d)
	}
	if err := s.Put(at, vals); err != nil {
		t.Fatal(err)
	}
	return vals
}

func wantKept(t *testing.T, s *values.Store, vals ...releases.Value) {
	t.Helper()
	for _, v := range vals {
		if got, ok, err := s.Get(v.Hash); err != nil || !ok || got != v.Data {
			t.Errorf("Get = %q, %t, %v, want %q", got, ok, err, v.Data)
		}
	}
}

func wantGone(t *testing.T, s *values.Store, vals ...releases.Value) {
	t.Helper()
	for _, v := range vals {
		if got, ok, err := s.Get(v.Hash); err != nil || ok {
			t.Errorf("Get of %q = %q, %t, %v, want none", v.Data, got, ok, err)
		}
	}
}

func only(vals ...releases.Value) func(string) bool {
	return func(hash string) bool {
		for _, v := range vals {
			if v.Hash == hash {
				return true
			}
		}
		return false
	}
}

func readAll(t *testing.T, dir string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var all bytes.Buffer
	for _, p := range paths {
		raw, err := os.ReadFile(filepath.Clean(p))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	return all.String()
}

func TestValuesSurviveReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "values")
	s := open(t, dir)
	a := put(t, s, start, "", "3", "with\nnewline and é", strings.Repeat("\x01", maxValue))
	b := put(t, s, start.Add(day), "next day")
	late := put(t, s, start.Add(-day), "clock set back")
	if err := s.Put(start, nil); err != nil {
		t.Fatal(err)
	}
	size := s.Size()
	if int64(len(readAll(t, dir))) != size {
		t.Errorf("Size = %d, files hold %d", size, len(readAll(t, dir)))
	}
	for range 2 {
		wantKept(t, s, a...)
		wantKept(t, s, b...)
		wantKept(t, s, late...)
		wantGone(t, s, releases.NewValue("3"))
		s = reopen(t, s, dir)
	}
	if s.Size() != size {
		t.Errorf("Size after reopen = %d, want %d", s.Size(), size)
	}
}

func TestEraseRemovesValueAndKey(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a := put(t, s, start, "3", "erase-me", "kept-1")
	b := put(t, s, start.Add(day), "erase-me-too", "kept-2")
	// The same delivery can arrive twice, on two days.
	if err := s.Put(start.Add(day), a[:2]); err != nil {
		t.Fatal(err)
	}
	gone := []releases.Value{a[0], a[1], b[0]}
	if n, err := s.Erase(only(gone...)); err != nil || n != 5 {
		t.Fatalf("Erase = %d, %v, want 5 copies", n, err)
	}
	onDisk := readAll(t, dir)
	for _, v := range gone {
		for _, trace := range []string{v.Hash, base64.StdEncoding.EncodeToString(v.Key)} {
			if strings.Contains(onDisk, trace) {
				t.Errorf("%q left %q on disk", v.Data, trace)
			}
		}
	}
	if strings.Contains(onDisk, "erase-me") {
		t.Error("an erased value is still on disk")
	}
	for range 2 {
		wantGone(t, s, gone...)
		wantKept(t, s, a[2], b[1])
		if n, err := s.Erase(only(gone...)); err != nil || n != 0 {
			t.Errorf("second Erase = %d, %v, want 0", n, err)
		}
		s = reopen(t, s, dir)
	}
	wantKept(t, s, put(t, s, start, "written after an erase")...)
}

func TestDropRemovesOlderDays(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, b, c := put(t, s, start, "a"), put(t, s, start.Add(day), "b"), put(t, s, start.Add(2*day), "c")
	if err := s.Drop(time.Time{}); err != nil {
		t.Fatal(err)
	}
	wantKept(t, s, a...)
	before := s.Size()
	if err := s.Drop(start.Add(day)); err != nil {
		t.Fatal(err)
	}
	if s.Size() >= before {
		t.Errorf("Size = %d after a drop, was %d", s.Size(), before)
	}
	for range 2 {
		wantGone(t, s, a...)
		wantKept(t, s, b...)
		wantKept(t, s, c...)
		s = reopen(t, s, dir)
	}
}

func TestTornTailLosesNothingAcknowledged(t *testing.T) {
	src := t.TempDir()
	s := open(t, src)
	acked := put(t, s, start, "one", "two")
	whole := s.Size()
	last := put(t, s, start, "torn")
	raw := readAll(t, src)
	for cut := int(whole); cut <= len(raw); cut++ {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, firstFile), []byte(raw[:cut]), durable.FileMode); err != nil {
			t.Fatal(err)
		}
		s := open(t, dir)
		wantKept(t, s, acked...)
		if cut == len(raw) {
			wantKept(t, s, last...)
			continue
		}
		wantGone(t, s, last...)
		wantKept(t, s, put(t, s, start, "after")...)
		wantKept(t, reopen(t, s, dir), acked...)
	}
}

// An erase cut short can leave any part of the line: none of it may stay readable, or be served.
func TestHalfErasedLineIsFinished(t *testing.T) {
	src := t.TempDir()
	s := open(t, src)
	vals := put(t, s, start, "before", "half-erased-value", "after")
	lines := strings.SplitAfter(readAll(t, src), newline)
	size := len(lines[1]) - 1
	for from := 0; from < size; from += 7 {
		for _, through := range []int{from + 1, size} {
			dir := t.TempDir()
			half := lines[1][:from] + strings.Repeat(" ", through-from) + lines[1][through:]
			if err := os.WriteFile(filepath.Join(dir, firstFile), []byte(lines[0]+half+lines[2]), durable.FileMode); err != nil {
				t.Fatal(err)
			}
			if half == lines[1] {
				continue
			}
			s := open(t, dir)
			wantKept(t, s, vals[0], vals[2])
			wantGone(t, s, vals[1])
			if got := strings.SplitAfter(readAll(t, dir), newline)[1]; strings.TrimSpace(got) != "" {
				t.Fatalf("blanked %d to %d: %q is left", from, through, got)
			}
		}
	}
}

func TestDamageWhileOpen(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	vals := put(t, s, start, "damaged", "wanted", "kept")
	path := filepath.Join(dir, firstFile)
	raw := []byte(readAll(t, dir))
	raw[bytes.Index(raw, []byte("damaged"))] = 'X'
	if err := os.WriteFile(path, raw, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.Get(vals[0].Hash); err == nil || ok {
		t.Errorf("Get of a damaged value = %q, %t", got, ok)
	}
	if n, err := s.Erase(only(vals[1])); err != nil || n != 1 {
		t.Errorf("Erase past a damaged line = %d, %v", n, err)
	}
	wantKept(t, s, vals[2])
	if err := os.WriteFile(path, []byte(newline), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(vals[2].Hash); err == nil || ok {
		t.Error("Get read past the end of the file")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(vals[2].Hash); !errors.Is(err, os.ErrNotExist) || ok {
		t.Errorf("Get without the file: %v", err)
	}
}

func TestFailedPutKeepsTheRest(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	kept := put(t, s, start, "kept")
	size := s.Size()
	limitFiles(t, size+20)
	lost := releases.NewValue("does not fit")
	if err := s.Put(start, []releases.Value{lost}); !errors.Is(err, syscall.EFBIG) {
		t.Fatalf("Put on a full disk: %v", err)
	}
	if n, err := s.Erase(only(lost)); err != nil || n != 0 {
		t.Errorf("Erase = %d, %v", n, err)
	}
	limitFiles(t, 1<<30)
	wantGone(t, s, lost)
	if len(readAll(t, dir)) != int(size) || s.Size() != size {
		t.Errorf("the failed write left %d bytes, want %d", len(readAll(t, dir)), size)
	}
	wantKept(t, s, append(put(t, s, start, "later"), kept...)...)
}

// The kernel then refuses a write halfway, as a full disk does.
func limitFiles(t *testing.T, size int64) {
	t.Helper()
	signal.Ignore(syscall.SIGXFSZ)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	limit := old
	limit.Cur = uint64(size)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
			t.Error(err)
		}
	})
}

func TestUnusableDayFile(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	path := filepath.Join(dir, firstFile)
	if err := os.MkdirAll(filepath.Join(path, "x"), durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(start, []releases.Value{releases.NewValue("a")}); err == nil {
		t.Error("Put wrote into a folder")
	}
	if _, err := s.Erase(func(string) bool { return true }); err == nil {
		t.Error("Erase skipped a file it cannot open")
	}
	if err := s.Drop(start.Add(day)); err == nil {
		t.Error("Drop skipped a file it cannot remove")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := values.Open(dir); err == nil {
		t.Error("Open skipped a file it cannot read")
	}
	if _, err := values.Open(filepath.Join(dir, "none", "values")); err != nil {
		t.Errorf("Open of a new folder: %v", err)
	}
}

func TestOpenRefusals(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := values.Open(file); err == nil {
		t.Error("opened a file as a store")
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.jsonl"), []byte("x"), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	if s.Size() != 0 {
		t.Error("counted a file that is not a day")
	}
	if _, err := values.Open(dir); !errors.Is(err, durable.ErrLocked) {
		t.Errorf("second Open: %v", err)
	}
}

func TestClosedStoreRefuses(t *testing.T) {
	s := open(t, t.TempDir())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, getErr := s.Get("x")
	_, eraseErr := s.Erase(only())
	for name, err := range map[string]error{
		"Put": s.Put(start, nil), "Get": getErr, "Erase": eraseErr, "Drop": s.Drop(start),
	} {
		if !errors.Is(err, values.ErrClosed) {
			t.Errorf("%s after Close: %v", name, err)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	const writers, rounds = 4, 15
	kept := make([][]releases.Value, writers)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range rounds {
				vals := []releases.Value{releases.NewValue(fmt.Sprint("keep", w, i)), releases.NewValue("drop")}
				if err := s.Put(start.Add(time.Duration(i%3)*day), vals); err != nil {
					t.Error(err)
				}
				if n, err := s.Erase(only(vals[1])); err != nil || n != 1 {
					t.Errorf("Erase = %d, %v", n, err)
				}
				wantKept(t, s, vals[0])
				kept[w] = append(kept[w], vals[0])
				_ = s.Size()
			}
		})
	}
	wg.Wait()
	s = reopen(t, s, dir)
	for _, vals := range kept {
		wantKept(t, s, vals...)
	}
	if strings.Contains(readAll(t, dir), `"drop"`) {
		t.Error("an erased value came back")
	}
}

func TestLineFormat(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	v := put(t, s, start, "a")[0]
	var got releases.Value
	_, body, _ := strings.Cut(readAll(t, dir), " ")
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Hash != releases.HashValue(got.Key, got.Data) || got.Hash != v.Hash {
		t.Errorf("stored %q, %v", body, err)
	}
}
