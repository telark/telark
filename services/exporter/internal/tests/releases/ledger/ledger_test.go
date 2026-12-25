package ledger

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func TestAppendFollowsTheDocumentedFormat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	if seqs := add(t, l, start, nameA, nameB); !slices.Equal(seqs, []uint64{one, two}) {
		t.Fatalf("seqs = %v", seqs)
	}
	if seqs, err := l.Append(start, nil); err != nil || seqs != nil {
		t.Fatalf("empty Append = %v, %v", seqs, err)
	}
	a, b := named(nameA), named(nameB)
	a.Seq, a.At, b.Seq, b.At = one, start, two, start
	first := line(t, "", a)
	want := first + line(t, strings.Fields(first)[none], b)
	raw := string(read(t, dir, plain20))
	if raw != want {
		t.Errorf("stored\n%swant\n%s", raw, want)
	}
	if l.Size() != int64(len(raw)) {
		t.Errorf("Size = %d, want %d", l.Size(), len(raw))
	}
	closeLedger(t, l)
	closeLedger(t, l)
	wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB)
}

func TestScanStartsAnywhere(t *testing.T) {
	t.Parallel()
	l := open(t, t.TempDir(), ledger.Options{})
	const total = three * two
	for i := range three {
		add(t, l, start.Add(time.Duration(i)*day), "x", "y")
	}
	for from := range uint64(total + two) {
		all := scan(t, l, from)
		want := total - max(int(from), one) + one
		if len(all) != max(want, none) || want > none && all[none].Seq != max(from, one) {
			t.Errorf("Scan(%d) = %d entries, want %d", from, len(all), want)
		}
	}
	stop := errors.New("stop")
	if err := l.Scan(two, func(model.Entry) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("Scan hid the callback's error: %v", err)
	}
}

func TestRotationByDayAndSize(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{SegmentBytes: 500})
	add(t, l, start, nameA)
	add(t, l, start, nameB)
	add(t, l, start, strings.Repeat(nameC, two*longName)) // larger than a segment, so it gets its own
	add(t, l, start.Add(day), nameD)
	closeLedger(t, l)
	for _, name := range []string{gzip20, meta20, segments + "/2026-12-20.1.jsonl.gz", plain21} {
		if !exists(dir, name) {
			t.Errorf("%s is missing", name)
		}
	}
	if exists(dir, plain20) {
		t.Error("a rotated segment kept its plain file")
	}
	wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB, strings.Repeat(nameC, two*longName), nameD)
}

func TestClockSetBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{SegmentBytes: longName}
	l := open(t, dir, opts)
	add(t, l, start.Add(day), nameA)
	add(t, l, start, nameB) // fits or not, it never opens an older day
	add(t, l, start.Add(-day), strings.Repeat(nameC, longName))
	add(t, l, start.Add(two*day), nameD)
	wantChain(t, l, nameA, nameB, strings.Repeat(nameC, longName), nameD)
	closeLedger(t, l)
	if exists(dir, plain20) || exists(dir, gzip20) {
		t.Error("a segment was opened before the last one")
	}
	wantChain(t, open(t, dir, opts), nameA, nameB, strings.Repeat(nameC, longName), nameD)
}

func TestSecondProcessIsLockedOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, ledger.ErrLocked) {
		t.Fatalf("second Open: %v", err)
	}
	add(t, l, start, nameB)
	closeLedger(t, l)
	wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB)
}

func TestClosedLedgerRefuses(t *testing.T) {
	t.Parallel()
	l := open(t, t.TempDir(), ledger.Options{})
	add(t, l, start, nameA)
	closeLedger(t, l)
	_, appendErr := l.Append(start, []model.Entry{named(nameB)})
	_, pruneErr := l.Prune(start)
	for name, err := range map[string]error{
		"Append": appendErr, "Prune": pruneErr, "Verify": l.Verify(),
		"Scan": l.Scan(one, func(model.Entry) error { return nil }),
	} {
		if !errors.Is(err, ledger.ErrClosed) {
			t.Errorf("%s after Close: %v", name, err)
		}
	}
}

func TestOtherWriterStopsAppends(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	head := read(t, dir, headFile)
	write(t, dir, headFile, headJSON(farSeq, otherHash))
	if _, err := l.Append(start, []model.Entry{named(nameB)}); !errors.Is(err, ledger.ErrOtherWriter) {
		t.Errorf("Append: %v", err)
	}
	if err := l.Verify(); !errors.Is(err, ledger.ErrOtherWriter) {
		t.Errorf("Verify: %v", err)
	}
	remove(t, dir, headFile)
	if _, err := l.Prune(start); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Prune without HEAD: %v", err)
	}
	write(t, dir, headFile, head)
	add(t, l, start, nameB)
	wantChain(t, l, nameA, nameB)
}

func TestOpenRefusesAnUnusableFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "file", nil)
	if _, err := ledger.Open(filepath.Join(dir, "file"), ledger.Options{}); err == nil {
		t.Error("opened a file as a ledger")
	}
	write(t, dir, "LOCK/x", nil)
	if _, err := ledger.Open(dir, ledger.Options{}); err == nil {
		t.Error("opened without its lock")
	}
}

func TestOpenLeavesOtherTempsAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "values/x.tmp", nil)
	write(t, dir, gzip20+".tmp", nil)
	write(t, dir, headFile+".tmp", []byte("half a HEAD"))
	add(t, open(t, dir, ledger.Options{}), start, nameA)
	if !exists(dir, "values/x.tmp") || exists(dir, gzip20+".tmp") {
		t.Error("Open must remove its own unfinished files, and only those")
	}
}

func inOrder(l *ledger.Ledger) error {
	var last uint64
	return l.Scan(none, func(e model.Entry) error {
		if e.Seq <= last {
			return fmt.Errorf("entry %d after %d", e.Seq, last)
		}
		last = e.Seq
		return nil
	})
}

func stopped(t *testing.T, errs <-chan error) {
	t.Helper()
	for range cap(errs) {
		select {
		case err := <-errs:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Minute):
			t.Fatal("a loop did not stop")
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{SegmentBytes: three * longName, Retention: two * day}
	l := open(t, dir, opts)
	const rounds, perDay, loops = 15, 3, 4
	done := make(chan struct{})
	errs := make(chan error, loops)
	loop := func(step func() error) {
		go func() {
			var err error
			for err == nil {
				select {
				case <-done:
					errs <- nil
					return
				default:
					err = step()
				}
			}
			errs <- err
		}()
	}
	loop(l.Verify)
	loop(func() error { return inOrder(l) })
	loop(func() error {
		_ = l.Size()
		_, err := l.Append(start, []model.Entry{named("other")})
		time.Sleep(time.Millisecond)
		return err
	})
	loop(func() error {
		_, err := l.Prune(start.Add(day))
		return err
	})
	for i := range rounds {
		now := start.Add(time.Duration(i) * day / perDay)
		add(t, l, now, "mine", "mine")
		if _, err := l.Prune(now); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	stopped(t, errs)
	head, _ := l.Head()
	closeLedger(t, l)
	l = open(t, dir, opts)
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
	all := scan(t, l, none)
	if all[len(all)-one].Seq != head || len(ofType(all, model.EntryPrune)) == none {
		t.Errorf("last entry %d, want %d, with prune entries", all[len(all)-one].Seq, head)
	}
}

func TestLockErrorIsShared(t *testing.T) {
	if !errors.Is(ledger.ErrLocked, durable.ErrLocked) {
		t.Error("callers check one lock error")
	}
}
