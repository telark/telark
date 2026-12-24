package ledger

import (
	"crypto/rand"
	"errors"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/values"
	"github.com/telark/telark/services/exporter/internal/tests/releases/testutil"
)

var errDrop = errors.New("drop failed")

func prune(t *testing.T, l *ledger.Ledger, now time.Time, want int) {
	t.Helper()
	if n, err := l.Prune(now); err != nil || n != want {
		t.Fatalf("Prune = %d, %v, want %d", n, err, want)
	}
}

func TestPruneByAge(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var through []time.Time
	opts := ledger.Options{Retention: two * day, Drop: func(at time.Time) error {
		through = append(through, at)
		return nil
	}}
	l := open(t, dir, opts)
	for i, name := range []string{nameA, nameB, nameC, nameD} {
		add(t, l, start.Add(time.Duration(i)*day), name)
	}
	prune(t, l, start.Add(two*day), none)
	prune(t, l, start.Add(three*day+time.Hour), two)
	prunes := ofType(wantChain(t, l, nameC, nameD), model.EntryPrune)
	if len(prunes) != two || prunes[none].Prune.Reason != model.PruneAge || prunes[none].Prune.LastSeq != one ||
		!prunes[none].Prune.From.Equal(start) || prunes[one].Prune.LastSeq != two {
		t.Errorf("prune entries = %+v", prunes)
	}
	if last := through[len(through)-one]; !last.Equal(start.Add(two * day)) {
		t.Errorf("dropped through %s", last)
	}
	// The segment that holds the prune entries of the first ones goes too.
	add(t, l, start.Add(4*day), "e")
	add(t, l, start.Add(5*day), nameF)
	prune(t, l, start.Add(30*day), three)
	wantChain(t, l, nameF)
	closeLedger(t, l)
	wantChain(t, open(t, dir, opts), nameF)
}

func TestPruneKeepsValuesOfTheEarliestTime(t *testing.T) {
	t.Parallel()
	var through time.Time
	l := open(t, t.TempDir(), ledger.Options{Retention: two * day, Drop: func(at time.Time) error {
		through = at
		return nil
	}})
	add(t, l, start, nameA)
	add(t, l, start.Add(3*day), nameB)
	add(t, l, start.Add(4*day), nameC)
	add(t, l, start.Add(day), "clock set back")
	if n, err := l.Prune(start.Add(4 * day)); err != nil || n != one {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	if !through.Equal(start.Add(day)) {
		t.Errorf("dropped through %s, but an entry of %s is kept", through, start.Add(day))
	}
}

func TestFailedDropRunsAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	calls, fail := none, true
	opts := ledger.Options{Retention: day, Drop: func(time.Time) error {
		calls++
		if fail {
			return errDrop
		}
		return nil
	}}
	l := open(t, dir, opts)
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	now := start.Add(day + time.Hour)
	for range two {
		if _, err := l.Prune(now); !errors.Is(err, errDrop) {
			t.Fatalf("Prune: %v", err)
		}
	}
	wantChain(t, l, nameB)
	fail = false
	for range two {
		if _, err := l.Prune(now); err != nil {
			t.Fatal(err)
		}
	}
	if calls != three {
		t.Errorf("%d drops, want two failed and one that worked", calls)
	}
	closeLedger(t, l)
	// The run before may have ended before its drop, so every start owes one.
	l = open(t, dir, opts)
	for range two {
		if _, err := l.Prune(now); err != nil {
			t.Fatal(err)
		}
	}
	if calls != three+one {
		t.Errorf("%d drops after a restart, want one more", calls)
	}
}

func TestPruneByDisk(t *testing.T) {
	t.Parallel()
	const room, slack, rounds, five = 10_000, 1000, 25, 5
	dir := t.TempDir()
	extra := int64(none)
	opts := ledger.Options{MaxBytes: reserve + room, SegmentBytes: room / five, Extra: func() int64 { return extra }}
	l := open(t, dir, opts)
	for range rounds {
		add(t, l, start, rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text())
		// The prune entry itself may go over: that is what the reserve is for.
		if l.Size() > room+slack {
			t.Fatalf("Size = %d, the limit is %d", l.Size(), room)
		}
	}
	all := scan(t, l, none)
	prunes := ofType(all, model.EntryPrune)
	if all[none].Seq == one || len(prunes) == none || prunes[none].Prune.Reason != model.PruneDisk {
		t.Fatalf("starts at %d with %d prune entries", all[none].Seq, len(prunes))
	}
	extra = room / two
	if n, err := l.Prune(start); err != nil || n == none {
		t.Errorf("Prune = %d, %v: values count toward the limit", n, err)
	}
	if l.Size()+extra > room+slack {
		t.Errorf("Size = %d with %d of values", l.Size(), extra)
	}
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
	closeLedger(t, l)
	if err := open(t, dir, opts).Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestLimitBelowOneSegment(t *testing.T) {
	t.Parallel()
	const room = 6000
	l := open(t, t.TempDir(), ledger.Options{MaxBytes: reserve + room})
	const rounds, repeats = 20, 50
	for range rounds {
		add(t, l, start, strings.Repeat("compresses well", repeats))
	}
	if all := scan(t, l, none); all[none].Seq == one || all[len(all)-one].Seq < rounds {
		t.Errorf("entries %d to %d", all[none].Seq, all[len(all)-one].Seq)
	}
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestFullLedgerStopsWithoutChurn(t *testing.T) {
	t.Parallel()
	const room = 5000
	dir := t.TempDir()
	store, err := values.Open(filepath.Join(dir, "values"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	opts := ledger.Options{MaxBytes: reserve + room, Extra: store.Size, Drop: store.Drop}
	l := open(t, dir, opts)
	add(t, l, start, nameA)
	big := releases.Sealed{Value: releases.Value{Hash: "big", Data: strings.Repeat("v", two*room)}}
	if err := store.Put(start, []releases.Sealed{big}); err != nil {
		t.Fatal(err)
	}
	seqs := make([]uint64, none, three)
	for range three {
		if _, err := l.Append(start, []model.Entry{named(nameB)}); !errors.Is(err, ledger.ErrFull) {
			t.Fatalf("Append over the limit: %v", err)
		}
		seq, _ := l.Head()
		seqs = append(seqs, seq)
	}
	if seqs[none] != seqs[two] {
		t.Errorf("HEAD moved on refused appends: %v", seqs)
	}
	// The next day the old values can go, so the ledger must start again by itself.
	add(t, l, start.Add(day), nameC)
	if _, ok, err := store.Get(big.Hash); ok || err != nil {
		t.Errorf("Get = %t, %v, want it dropped", ok, err)
	}
	closeLedger(t, l)
	wantChain(t, open(t, dir, opts), nameC)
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

func TestFullDiskUndoesThePartialLine(t *testing.T) {
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA, nameB)
	raw := read(t, dir, plain20)
	limitFiles(t, uint64(len(raw))+halfLine)
	for range two {
		if _, err := l.Append(start, []model.Entry{named(nameC)}); !errors.Is(err, syscall.EFBIG) {
			t.Fatalf("Append on a full disk: %v", err)
		}
	}
	if string(read(t, dir, plain20)) != string(raw) {
		t.Error("half a line was left behind")
	}
	wantChain(t, l, nameA, nameB)
	limitFiles(t, reserve)
	add(t, l, start, nameD)
	wantChain(t, l, nameA, nameB, nameD)
}

func TestFailedHeadWriteUndoesTheAppend(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	write(t, dir, headFile+".tmp/x", nil)
	if _, err := l.Append(start, []model.Entry{named(nameB)}); err == nil {
		t.Fatal("Append without HEAD succeeded")
	}
	wantChain(t, l, nameA)
	remove(t, dir, headFile+".tmp/x", headFile+".tmp")
	add(t, l, start, nameC)
	wantChain(t, l, nameA, nameC)
}

// A segment that cannot be compressed must still take the prune entry that frees the room for it.
func TestFailedSealCanStillPrune(t *testing.T) {
	t.Parallel()
	for _, blocked := range []string{gzip21 + ".tmp", meta21 + ".tmp"} {
		t.Run(filepath.Base(blocked), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			opts := ledger.Options{Retention: day}
			l := open(t, dir, opts)
			add(t, l, start, nameA)
			add(t, l, start.Add(day), nameB)
			write(t, dir, blocked+"/x", nil)
			later := start.Add(day + time.Hour)
			if _, err := l.Append(start.Add(two*day), []model.Entry{named(nameC)}); err == nil {
				t.Fatal("rotated without its files")
			}
			wantChain(t, l, nameA, nameB)
			if n, err := l.Prune(later); err != nil || n != one {
				t.Fatalf("Prune = %d, %v", n, err)
			}
			wantChain(t, l, nameB)
			remove(t, dir, blocked+"/x", blocked)
			add(t, l, start.Add(two*day), nameD)
			closeLedger(t, l)
			wantChain(t, open(t, dir, opts), nameB, nameD)
		})
	}
}
