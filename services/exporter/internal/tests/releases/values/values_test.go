package values

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/values"
	"github.com/telark/telark/services/exporter/internal/tests/releases/testutil"
)

const (
	day       = 24 * time.Hour
	maxValue  = 4 << 10
	newline   = "\n"
	firstFile = "2026-12-20.jsonl"
	digit     = "3"
	other     = "x"
	stays     = "kept"
	eraseText = "Erase = %d, %v"
	halfLine  = 20
	roomy     = 1 << 30
	noList    = 0o300

	none = 0
	one  = 1
	two  = 2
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

// The store never looks into a value, so readable data stands in for a sealed one.
func newValue(data string) releases.Sealed {
	return releases.Sealed{
		Place: releases.Place{Resource: "configmaps", Name: "cart", Path: "data.mode", Side: releases.SideNew},
		Value: releases.Value{Hash: rand.Text(), KeyID: "key", Data: data},
	}
}

func put(t *testing.T, s *values.Store, at time.Time, data ...string) []releases.Sealed {
	t.Helper()
	vals := make([]releases.Sealed, len(data))
	for i, d := range data {
		vals[i] = newValue(d)
	}
	if err := s.Put(at, vals); err != nil {
		t.Fatal(err)
	}
	return vals
}

func wantKept(t *testing.T, s *values.Store, vals ...releases.Sealed) {
	t.Helper()
	for _, v := range vals {
		if got, ok, err := s.Get(v.Hash); err != nil || !ok || got != v {
			t.Errorf("Get = %+v, %t, %v, want %+v", got, ok, err, v)
		}
	}
}

func wantGone(t *testing.T, s *values.Store, vals ...releases.Sealed) {
	t.Helper()
	for _, v := range vals {
		if got, ok, err := s.Get(v.Hash); err != nil || ok {
			t.Errorf("Get of %q = %+v, %t, %v, want none", v.Data, got, ok, err)
		}
	}
}

func only(vals ...releases.Sealed) func(*releases.Sealed) bool {
	return func(found *releases.Sealed) bool {
		for _, v := range vals {
			if v == *found {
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
		_, _ = all.Write(raw)
	}
	return all.String()
}

func TestValuesSurviveReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "values")
	s := open(t, dir)
	a := put(t, s, start, "", digit, "with\nnewline and é", strings.Repeat("\x01", maxValue))
	b := put(t, s, start.Add(day), "next day")
	late := put(t, s, start.Add(-day), "clock set back")
	if err := s.Put(start, nil); err != nil {
		t.Fatal(err)
	}
	size := s.Size()
	if int64(len(readAll(t, dir))) != size {
		t.Errorf("Size = %d, files hold %d", size, len(readAll(t, dir)))
	}
	for range two {
		wantKept(t, s, a...)
		wantKept(t, s, b...)
		wantKept(t, s, late...)
		wantGone(t, s, newValue(digit))
		s = reopen(t, s, dir)
	}
	if s.Size() != size {
		t.Errorf("Size after reopen = %d, want %d", s.Size(), size)
	}
}

func TestEraseRemovesValueAndKey(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a := put(t, s, start, digit, "erase-me", "kept-1")
	b := put(t, s, start.Add(day), "erase-me-too", "kept-2")
	// The same delivery can arrive twice, on two days.
	if err := s.Put(start.Add(day), a[:2]); err != nil {
		t.Fatal(err)
	}
	const copies = 5
	gone := []releases.Sealed{a[none], a[one], b[none]}
	if n, err := s.Erase(only(gone...)); err != nil || n != copies {
		t.Fatalf("Erase = %d, %v, want %d copies", n, err, copies)
	}
	onDisk := readAll(t, dir)
	for _, v := range gone {
		if strings.Contains(onDisk, v.Hash) {
			t.Errorf("%q left %q on disk", v.Data, v.Hash)
		}
	}
	if strings.Contains(onDisk, "erase-me") {
		t.Error("an erased value is still on disk")
	}
	for range two {
		wantGone(t, s, gone...)
		wantKept(t, s, a[2], b[1])
		if n, err := s.Erase(only(gone...)); err != nil || n != none {
			t.Errorf("second Erase = %d, %v, want 0", n, err)
		}
		s = reopen(t, s, dir)
	}
	wantKept(t, s, put(t, s, start, "written after an erase")...)
}

// A value written again after an erase has the hash of the erased copy, but a higher epoch.
func TestEraseOfOneCopyKeepsTheOther(t *testing.T) {
	for _, erased := range []int{none, one} {
		dir := t.TempDir()
		s := open(t, dir)
		copies := []releases.Sealed{newValue(digit), {}}
		copies[one] = copies[none]
		copies[one].Epoch++
		for _, v := range copies {
			if err := s.Put(start, []releases.Sealed{v}); err != nil {
				t.Fatal(err)
			}
		}
		if n, err := s.Erase(only(copies[erased])); err != nil || n != one {
			t.Fatalf(eraseText, n, err)
		}
		wantKept(t, s, copies[one-erased])
		wantKept(t, reopen(t, s, dir), copies[one-erased])
	}
}

func TestEraseCutsWhatAFailedPutLeft(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	kept := put(t, s, start, stays)
	raw := readAll(t, dir)
	if err := os.WriteFile(filepath.Join(dir, firstFile), []byte(raw+raw[:halfLine]), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Erase(only()); err != nil || n != none {
		t.Errorf(eraseText, n, err)
	}
	if got := readAll(t, dir); got != raw {
		t.Errorf("%q is left, want %q", got, raw)
	}
	wantKept(t, s, kept...)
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
	for range two {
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
	const stride = 7
	size := len(lines[one]) - one
	for from := none; from < size; from += stride {
		for _, through := range []int{from + one, size} {
			dir := t.TempDir()
			half := lines[one][:from] + strings.Repeat(" ", through-from) + lines[one][through:]
			if err := os.WriteFile(filepath.Join(dir, firstFile), []byte(lines[none]+half+lines[two]), durable.FileMode); err != nil {
				t.Fatal(err)
			}
			if half == lines[one] {
				continue
			}
			s := open(t, dir)
			wantKept(t, s, vals[none], vals[two])
			wantGone(t, s, vals[one])
			if got := strings.SplitAfter(readAll(t, dir), newline)[one]; strings.TrimSpace(got) != "" {
				t.Fatalf("blanked %d to %d: %q is left", from, through, got)
			}
		}
	}
}

func TestDamageWhileOpen(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	vals := put(t, s, start, "damaged", "wanted", stays)
	path := filepath.Join(dir, firstFile)
	raw := []byte(readAll(t, dir))
	raw[bytes.Index(raw, []byte("damaged"))] = 'X'
	if err := os.WriteFile(path, raw, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.Get(vals[none].Hash); err == nil || ok {
		t.Errorf("Get of a damaged value = %+v, %t", got, ok)
	}
	if n, err := s.Erase(only(vals[one])); err != nil || n != one {
		t.Errorf("Erase past a damaged line = %d, %v", n, err)
	}
	wantGone(t, s, vals[none])
	wantKept(t, s, vals[two])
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
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	s := open(t, dir)
	kept := put(t, s, start, stays)
	size := s.Size()
	limitFiles(t, uint64(len(readAll(t, dir)))+halfLine)
	lost := newValue("does not fit")
	if err := s.Put(start, []releases.Sealed{lost}); !errors.Is(err, syscall.EFBIG) {
		t.Fatalf("Put on a full disk: %v", err)
	}
	if n, err := s.Erase(only(lost)); err != nil || n != none {
		t.Errorf(eraseText, n, err)
	}
	limitFiles(t, roomy)
	wantGone(t, s, lost)
	if len(readAll(t, dir)) != int(size) || s.Size() != size {
		t.Errorf("the failed write left %d bytes, want %d", len(readAll(t, dir)), size)
	}
	wantKept(t, s, append(put(t, s, start, "later"), kept...)...)
}

// A value that could not be blanked counts as stored, until an erase that gets through.
func TestFailedEraseCanRunAgain(t *testing.T) {
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	s := open(t, dir)
	vals := put(t, s, start, stays, "asked-for")
	raw := readAll(t, dir)
	limitFiles(t, halfLine)
	if _, err := s.Erase(only(vals[one])); !errors.Is(err, syscall.EFBIG) || strings.Contains(err.Error(), vals[one].Data) {
		t.Errorf("Erase on a disk that refuses it: %v", err)
	}
	if readAll(t, dir) != raw {
		t.Error("a failed erase changed the file")
	}
	wantKept(t, s, vals...)
	limitFiles(t, roomy)
	if n, err := s.Erase(only(vals[one])); err != nil || n != one {
		t.Errorf(eraseText, n, err)
	}
	if strings.Contains(readAll(t, dir), vals[one].Data) {
		t.Error("the value can still be read")
	}
	s = reopen(t, s, dir)
	wantGone(t, s, vals[one])
	wantKept(t, s, vals[none])
}

func TestShortLineThatCannotBeBlanked(t *testing.T) {
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	s := open(t, dir)
	vals := put(t, s, start, stays)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	raw := readAll(t, dir) + other + newline
	if err := os.WriteFile(filepath.Join(dir, firstFile), []byte(raw), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	limitFiles(t, halfLine)
	if _, err := values.Open(dir); !errors.Is(err, syscall.EFBIG) {
		t.Errorf("Open on a disk that refuses it: %v", err)
	}
	if readAll(t, dir) != raw {
		t.Error("a failed start changed the file")
	}
	limitFiles(t, roomy)
	s = open(t, dir)
	wantKept(t, s, append(put(t, s, start, "later"), vals...)...)
	if strings.Contains(readAll(t, dir), newline+other+newline) {
		t.Error("the damaged line is still there")
	}
}

// A failed read is not the end of the file: nothing may be cut there.
func TestDayFileThatCannotBeRead(t *testing.T) {
	const unreadable = "/proc/self/mem"
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has a file that opens for writing and refuses to be read")
	}
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, firstFile)
	if err := os.Symlink(unreadable, path); err != nil {
		t.Fatal(err)
	}
	if _, err := values.Open(dir); !errors.Is(err, syscall.EIO) || errors.Is(err, syscall.EINVAL) {
		t.Errorf("Open = %v, want only the failed read", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	wantKept(t, s, put(t, s, start, stays)...)
}

func TestUnsyncedFolderIsNoStoredValue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	allow := func() {
		if err := os.Chmod(dir, durable.DirMode); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(allow)
	if err := os.Chmod(dir, noList); err != nil {
		t.Fatal(err)
	}
	v := newValue("asked-for")
	if err := s.Put(start, []releases.Sealed{v}); !errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), v.Data) {
		t.Errorf("Put = %v, want no permission", err)
	}
	wantGone(t, s, v)
	allow()
	if err := s.Put(start, []releases.Sealed{v}); err != nil {
		t.Fatal(err)
	}
	if text := readAll(t, dir); strings.Count(text, v.Data) != one {
		t.Errorf("stored %q, want the value once", text)
	}
	wantKept(t, reopen(t, s, dir), v)
}

// The kernel then refuses a write halfway, as a full disk does.
func limitFiles(t *testing.T, size uint64) {
	t.Helper()
	signal.Ignore(syscall.SIGXFSZ)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	limit := old
	limit.Cur = size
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
	if err := os.MkdirAll(filepath.Join(path, other), durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(start, []releases.Sealed{newValue("a")}); err == nil {
		t.Error("Put wrote into a folder")
	}
	if _, err := s.Erase(func(*releases.Sealed) bool { return true }); err == nil {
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
	if err := os.WriteFile(filepath.Join(dir, "notes.jsonl"), []byte(other), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	if s.Size() != none {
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
	_, _, getErr := s.Get(other)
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
	kept := make([][]releases.Sealed, writers)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range rounds {
				vals := []releases.Sealed{newValue(fmt.Sprint("keep", w, i)), newValue("drop")}
				if err := s.Put(start.Add(time.Duration(i%3)*day), vals); err != nil {
					t.Error(err)
				}
				if n, err := s.Erase(only(vals[one])); err != nil || n != one {
					t.Errorf(eraseText, n, err)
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

// The checksum matches, but what it covers is no value. No error may quote it.
func TestLineThatIsNoValue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	vals := put(t, s, start, stays)
	body := []byte(`{"h":["quoted"]}`)
	line := fmt.Appendf(nil, "%08x %s\n", crc32.ChecksumIEEE(body), body)
	path := filepath.Join(dir, firstFile)
	if err := os.WriteFile(path, append([]byte(readAll(t, dir)), line...), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	s = reopen(t, s, dir)
	wantKept(t, s, vals...)
	if text := readAll(t, dir); strings.Contains(text, "quoted") {
		t.Errorf("the line is still there: %q", text)
	}
}

func TestLineFormat(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	v := put(t, s, start, "a")[none]
	var got releases.Sealed
	_, body, _ := strings.Cut(readAll(t, dir), " ")
	if err := json.Unmarshal([]byte(body), &got); err != nil || got != v {
		t.Errorf("stored %q, %v", body, err)
	}
}
