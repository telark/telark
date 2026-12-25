package ledger

import (
	"bytes"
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
			all := wantChain(t, open(t, dir, ledger.Options{}), names...)
			if len(ofType(all, model.EntryGap)) != len(names) {
				t.Error("a gap for an entry its source sends again")
			}
			notes := ofType(all, model.EntryRecovery)
			if torn := cut > acked && cut < len(full); torn != (len(notes) == one) {
				t.Errorf("cut at %d of %d: %d recovery entries", cut, len(full), len(notes))
			}
			for _, e := range notes {
				if e.Recovery.File != plain20 || e.Recovery.Bytes != int64(cut-acked) {
					t.Errorf("recovery = %+v, want %d bytes of %s", *e.Recovery, cut-acked, plain20)
				}
			}
		})
	}
}

// Pages of one append can reach the disk in any order, so junk can also end in a newline.
func TestJunkAfterHeadIsDropped(t *testing.T) {
	t.Parallel()
	dir, full, acked := twoAndThird(t)
	junk := append(bytes.Clone(full[:acked]), make([]byte, junkSize)...)
	write(t, dir, plain20, append(junk, full[acked:]...))
	l := open(t, dir, ledger.Options{})
	if all := wantChain(t, l, nameA, nameB); len(all) != three {
		t.Fatalf("%d entries, want the two and a recovery", len(all))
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

func TestHeadThatDoesNotMatch(t *testing.T) {
	t.Parallel()
	src, full, acked := twoAndThird(t)
	cut := bytes.IndexByte(full, '\n') + one + few
	hash := string(bytes.Fields(full[acked:])[none])
	sealed := t.TempDir()
	l := open(t, sealed, ledger.Options{})
	add(t, l, start, nameA, nameB)
	add(t, l, start.Add(day), nameC)
	closeLedger(t, l)
	both, all := []string{nameA, nameB}, []string{nameA, nameB, nameC}
	for name, c := range map[string]struct {
		from  string
		head  []byte
		file  []byte
		names []string
		want  model.Damage
	}{
		"ahead by a line":     {src, headJSON(three, hash), full[:acked], both, model.Damage{File: plain20, FirstSeq: three, LastSeq: three}},
		"ahead of a torn one": {src, headJSON(three, hash), full[:acked+few], both, model.Damage{File: plain20, FirstSeq: three, LastSeq: three}},
		"ahead of all":        {src, headJSON(three, hash), nil, nil, model.Damage{File: plain20, FirstSeq: one, LastSeq: three}},
		"acknowledged damage": {src, headJSON(two, otherHash), full[:cut], both[:one], model.Damage{File: plain20, FirstSeq: two, LastSeq: two}},
		"another hash":        {src, headJSON(one, otherHash), full, all, model.Damage{File: headFile}},
		"not JSON":            {src, []byte("{"), full, all, model.Damage{File: headFile}},
		"empty over a chain":  {sealed, headJSON(none, ""), nil, all, model.Damage{File: headFile}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, c.from)
			write(t, dir, headFile, c.head)
			if c.from == src {
				write(t, dir, plain20, c.file)
			}
			got := wantDamaged(t, dir, c.names...)
			if got.File != c.want.File || got.FirstSeq != c.want.FirstSeq || got.LastSeq != c.want.LastSeq {
				t.Errorf("damage = %+v, want %+v", got, c.want)
			}
			kept, raw := got.File, c.file
			if got.File == headFile {
				kept, raw = got.Kept, c.head
			}
			if !bytes.Equal(read(t, dir, kept), raw) {
				t.Errorf("%s was not kept as it was", got.File)
			}
		})
	}
}

func TestHeadGoneAndTheLastLineTorn(t *testing.T) {
	t.Parallel()
	dir, full, acked := twoAndThird(t)
	remove(t, dir, headFile)
	write(t, dir, plain20, full[:acked+few])
	l := open(t, dir, ledger.Options{})
	damages := damagesOf(t, l)
	if len(damages) != two || damages[none].File != headFile || !damages[none].Missing || damages[one].File != plain20 {
		t.Errorf("damages = %+v, want HEAD and the segment", damages)
	}
	wantNames(t, l, nameA, nameB)
}

func TestHeadWithoutAnySegment(t *testing.T) {
	t.Parallel()
	dir, _, _ := twoAndThird(t)
	remove(t, dir, plain20)
	if got := wantDamaged(t, dir); !got.Missing || got.FirstSeq != one || got.LastSeq != two {
		t.Errorf("damage = %+v, want entries 1 and 2 missing", got)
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
