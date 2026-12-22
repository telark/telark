package ledger

import (
	"bytes"
	"errors"
	"io/fs"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// twoAndThird returns a ledger whose HEAD is at entry 2, while its file may hold a third.
func twoAndThird(t *testing.T) (dir string, full []byte, acked int) {
	t.Helper()
	dir = t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA, nameB)
	head := read(t, dir, headFile)
	acked = len(read(t, dir, plain20))
	add(t, l, start, nameC)
	closeLedger(t, l)
	write(t, dir, headFile, head)
	return dir, read(t, dir, plain20), acked
}

func TestTornLastLineAtEveryOffset(t *testing.T) {
	t.Parallel()
	src, full, acked := twoAndThird(t)
	head := read(t, src, headFile)
	for cut := acked; cut <= len(full); cut++ {
		t.Run(strconv.Itoa(cut), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, dir, headFile, head)
			write(t, dir, plain20, full[:cut])
			names := []string{nameA, nameB}
			if cut == len(full) {
				names = append(names, nameC)
			}
			gaps := none
			for _, e := range wantChain(t, open(t, dir, ledger.Options{}), names...) {
				if e.Gap.Kind == model.GapTorn && e.Gap.Start.Equal(start) {
					gaps++
				}
			}
			if torn := cut > acked && cut < len(full); torn != (gaps == one) {
				t.Errorf("cut at %d of %d: %d gap entries", cut, len(full), gaps)
			}
		})
	}
}

// Pages of one append can reach the disk in any order, so junk can also end in a newline.
func TestJunkAfterHeadBecomesOneGap(t *testing.T) {
	t.Parallel()
	dir, full, acked := twoAndThird(t)
	junk := append(bytes.Clone(full[:acked]), make([]byte, junkSize)...)
	write(t, dir, plain20, append(junk, full[acked:]...))
	l := open(t, dir, ledger.Options{})
	if all := wantChain(t, l, nameA, nameB); len(all) != three {
		t.Fatalf("%d entries, want the two and a gap", len(all))
	}
	add(t, l, start, nameD)
	closeLedger(t, l)
	wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB, nameD)
}

func TestFirstAppendCutShort(t *testing.T) {
	t.Parallel()
	_, full, acked := twoAndThird(t)
	for name, c := range map[string]struct {
		raw   []byte
		names []string
	}{
		"empty file":  {raw: nil},
		"torn line":   {raw: full[:halfLine]},
		"whole lines": {raw: full[:acked], names: []string{nameA, nameB}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, dir, headFile, headJSON(none, ""))
			write(t, dir, plain20, c.raw)
			l := open(t, dir, ledger.Options{})
			wantChain(t, l, c.names...)
			add(t, l, start.Add(day), "next")
			wantChain(t, l, append(c.names, "next")...)
		})
	}
}

func TestHeadThatNeverMatchesIsNotRepaired(t *testing.T) {
	t.Parallel()
	src, full, acked := twoAndThird(t)
	firstLine := bytes.IndexByte(full, '\n') + one
	hash := string(bytes.Fields(full[acked:])[none])
	sealed := t.TempDir()
	l := open(t, sealed, ledger.Options{})
	add(t, l, start, nameA, nameB)
	add(t, l, start.Add(day), nameC)
	closeLedger(t, l)
	for name, c := range map[string]struct {
		from string
		head []byte
		file []byte
	}{
		"ahead by a line":     {src, headJSON(three, hash), full[:acked]},
		"ahead of a torn one": {src, headJSON(three, hash), full[:acked+few]},
		"ahead of all":        {src, headJSON(three, hash), nil},
		"acknowledged damage": {src, headJSON(two, otherHash), full[:firstLine+few]},
		"another hash":        {src, headJSON(one, otherHash), full},
		"not JSON":            {src, []byte("{"), full},
		"empty over a chain":  {sealed, headJSON(none, ""), nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, c.from)
			write(t, dir, headFile, c.head)
			if c.from == src {
				write(t, dir, plain20, c.file)
			}
			if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, ledger.ErrHead) {
				t.Fatalf("Open: %v", err)
			}
			if !bytes.Equal(read(t, dir, headFile), c.head) || c.from == src && !bytes.Equal(read(t, dir, plain20), c.file) {
				t.Error("a refused ledger was changed")
			}
		})
	}
	remove(t, src, headFile)
	if _, err := ledger.Open(src, ledger.Options{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open without HEAD: %v", err)
	}
	remove(t, src, plain20)
	write(t, src, headFile, headJSON(two, otherHash))
	if _, err := ledger.Open(src, ledger.Options{}); !errors.Is(err, ledger.ErrHead) {
		t.Errorf("Open without segments: %v", err)
	}
}

func TestHeadBehindIsReplayedAcrossASegment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA, nameB)
	head := read(t, dir, headFile)
	add(t, l, start.Add(day), nameC, nameD)
	closeLedger(t, l)
	write(t, dir, headFile, head)
	wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB, nameC, nameD)
}

// The states a crash can leave between two steps of a rotation, built from the files before and after it.
func TestCrashAtEachSealStep(t *testing.T) {
	t.Parallel()
	before := t.TempDir()
	l := open(t, before, ledger.Options{})
	add(t, l, start, nameA, nameB)
	closeLedger(t, l)
	after := clone(t, before)
	l = open(t, after, ledger.Options{})
	add(t, l, start.Add(day), nameC)
	closeLedger(t, l)
	zipped, meta, next := read(t, after, gzip20), read(t, after, meta20), read(t, after, plain21)

	for name, c := range map[string]struct {
		files map[string][]byte
		plain bool
		names []string
	}{
		"half a gzip file":        {map[string][]byte{gzip20 + ".tmp": zipped[:few]}, true, nil},
		"gzip without manifest":   {map[string][]byte{gzip20: zipped}, true, nil},
		"half a manifest":         {map[string][]byte{gzip20: zipped, meta20 + ".tmp": meta[:few]}, true, nil},
		"plain file still there":  {map[string][]byte{gzip20: zipped, meta20: meta}, true, nil},
		"plain file removed":      {map[string][]byte{gzip20: zipped, meta20: meta}, false, nil},
		"next segment empty":      {map[string][]byte{gzip20: zipped, meta20: meta, plain21: nil}, false, nil},
		"next segment not acked":  {map[string][]byte{gzip20: zipped, meta20: meta, plain21: next}, false, []string{nameC}},
		"next segment half there": {map[string][]byte{gzip20: zipped, meta20: meta, plain21: next[:halfLine]}, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, before)
			for path, raw := range c.files {
				write(t, dir, path, raw)
			}
			if !c.plain {
				remove(t, dir, plain20)
			}
			names := slices.Concat([]string{nameA, nameB}, c.names)
			l := open(t, dir, ledger.Options{})
			wantChain(t, l, names...)
			add(t, l, start.Add(two*day), nameZ)
			closeLedger(t, l)
			wantChain(t, open(t, dir, ledger.Options{}), append(names, nameZ)...)
		})
	}
}

func TestCrashAtEachPruneStep(t *testing.T) {
	t.Parallel()
	before := t.TempDir()
	l := open(t, before, ledger.Options{})
	add(t, l, start, nameA, nameB)
	add(t, l, start.Add(day), nameC)
	closeLedger(t, l)
	after := clone(t, before)
	opts := ledger.Options{Retention: day}
	now := start.Add(day + time.Hour)
	l = open(t, after, opts)
	if n, err := l.Prune(now); err != nil || n != one {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	closeLedger(t, l)
	pruned, head := read(t, after, plain21), read(t, after, headFile)

	for name, c := range map[string]struct {
		open, head []byte
		gone       []string
		kept       bool
	}{
		"half a prune entry": {pruned[:len(pruned)-few], read(t, before, headFile), nil, true},
		"HEAD not written":   {pruned, read(t, before, headFile), nil, false},
		"nothing deleted":    {pruned, head, nil, false},
		"gzip file deleted":  {pruned, head, []string{gzip20}, false},
		"both deleted":       {pruned, head, []string{gzip20, meta20}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, before)
			write(t, dir, plain21, c.open)
			write(t, dir, headFile, c.head)
			remove(t, dir, c.gone...)
			names := []string{nameC}
			if c.kept {
				names = []string{nameA, nameB, nameC}
			}
			dropped := none
			l := open(t, dir, ledger.Options{Drop: func(time.Time) error { dropped++; return nil }})
			wantChain(t, l, names...)
			if exists(dir, gzip20) != c.kept || exists(dir, meta20) != c.kept {
				t.Error("the files do not match the prune entry")
			}
			if _, err := l.Prune(now); err != nil || dropped != one {
				t.Errorf("Prune: %v, %d drops: values may have outlived the crash", err, dropped)
			}
			add(t, l, start.Add(two*day), nameZ)
			closeLedger(t, l)
			wantChain(t, open(t, dir, ledger.Options{}), slices.Concat(names, []string{nameZ})...)
		})
	}
}

func TestLargeSegmentStaysOutOfMemory(t *testing.T) {
	const perBatch, limit, nearlyFull, eager = 2000, 8 << 20, 12 << 20, 10
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	names := make([]string, perBatch)
	for i := range names {
		names[i] = strings.Repeat("n", three*longName)
	}
	for l.Size() < nearlyFull {
		add(t, l, start, names...)
	}
	closeLedger(t, l)
	// An eager collector keeps the heap close to what is still in use.
	defer debug.SetGCPercent(debug.SetGCPercent(eager))
	l = open(t, dir, ledger.Options{})
	var stats runtime.MemStats
	err := l.Scan(none, func(e model.Entry) error {
		if e.Seq%perBatch == none {
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc > limit {
				t.Errorf("entry %d: %d bytes in memory", e.Seq, stats.HeapAlloc)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	add(t, l, start.Add(day), "next")
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
}
