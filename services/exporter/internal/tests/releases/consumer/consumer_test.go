package consumer_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	page    = 256
	longest = 30
)

var errValkey = errors.New("valkey is away")

func signed(t *testing.T, key, raw string) string {
	t.Helper()
	entry, ok := authz.SignRedisEntry(key, releases.Stream, raw)
	if !ok {
		t.Fatal("the entry was not signed")
	}
	return entry
}

func TestRefusedEntriesAreCountedAndRemoved(t *testing.T) {
	t.Parallel()
	const good = `{"cv":1,"k":"write","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z","w":{"u":"u1","v":"11"}}`
	const otherKey = "fedcba9876543210fedcba9876543210"
	refused := map[string]string{
		"unsigned":             good,
		"signed by another":    signed(t, otherKey, good),
		"no JSON":              signed(t, signingKey, `{`),
		"no producer":          signed(t, signingKey, `{"cv":1,"k":"loss","s":1,"at":"2026-03-02T10:00:00Z"}`),
		"no sequence":          signed(t, signingKey, `{"cv":1,"k":"loss","p":"watch-0","at":"2026-03-02T10:00:00Z"}`),
		"no time":              signed(t, signingKey, `{"cv":1,"k":"loss","p":"watch-0","s":1}`),
		"no kind":              signed(t, signingKey, `{"cv":1,"p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z"}`),
		"a write without one":  signed(t, signingKey, `{"cv":1,"k":"write","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z"}`),
		"a write of no object": signed(t, signingKey, `{"cv":1,"k":"write","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z","w":{"v":"11"}}`),
		"a write of no version": signed(t, signingKey,
			`{"cv":1,"k":"write","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z","w":{"u":"u1"}}`),
		"a scope without one":  signed(t, signingKey, `{"cv":1,"k":"scope","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z"}`),
		"a policy without one": signed(t, signingKey, `{"cv":1,"k":"policy","p":"watch-0","s":1,"at":"2026-03-02T10:00:00Z"}`),
	}
	w := start(t)
	for _, entry := range refused {
		w.add(entry)
	}
	if _, err := w.valkey.XAdd(releases.Stream, "*", []string{"other", good}); err != nil {
		t.Fatal(err)
	}
	w.add(signed(t, signingKey, good))
	w.cycle(t0)
	if got, want := w.consumer.Refused(), uint64(len(refused)+one); got != want {
		t.Errorf("refused = %d, want %d", got, want)
	}
	if n := w.pending(); n != none {
		t.Errorf("%d entries are left in the stream", n)
	}
	if n := w.count(model.EntryWrite); n != one {
		t.Errorf("stored writes = %d, want the good one", n)
	}
}

func TestValuesAreStoredBeforeTheEntryThatNamesThem(t *testing.T) {
	t.Parallel()
	w := start(t)
	rec := write(t0, v10, v11)
	rec = valued(rec)
	w.send(first, rec)
	w.used = func() int64 {
		if _, ok, err := w.values.Get(secretHash); err != nil || !ok {
			t.Errorf("before the append: stored = %t, %v", ok, err)
		}
		return none
	}
	w.cycle(t0)
	if stored := w.entries()[none].Record; stored == nil || stored.Write == nil || len(stored.Values) != none {
		t.Errorf("entry = %+v, want the write without its values", stored)
	}
}

// Both a sender that got no answer and an audit input repeat themselves, in one batch or after it.
func TestWhatIsSentTwiceIsStoredOnce(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.seqs[first] = none
	w.send(first, scope())
	w.cycle(t0)
	if n := w.count(model.EntryScope); n != one {
		t.Errorf("scopes = %d, want one", n)
	}
	event := patch(t0, alice, v10)
	for range two {
		w.seqs[first] = one
		w.send(first, write(t0, v10, v11))
		w.seqs[first] = one
		w.send(first, write(t0, v10, v11))
		w.take(t0, event, event)
	}
	if writes, events := w.count(model.EntryWrite), w.count(model.EntryAudit); writes != one || events != one {
		t.Errorf("writes = %d, events = %d, want one each", writes, events)
	}
}

func TestValkeyErrorsLoseNothing(t *testing.T) {
	t.Parallel()
	// The erase epoch comes before the first read of the stream.
	for _, failing := range []string{"get", "xrange"} {
		t.Run(failing, func(t *testing.T) {
			t.Parallel()
			valkeyErrorsLoseNothing(t, failing)
		})
	}
}

func valkeyErrorsLoseNothing(t *testing.T, failing string) {
	t.Helper()
	w := start(t)
	w.send(first, scope())
	w.send(first, listed())
	var tried []int
	now := time.Duration(none)
	w.command = func(name string) error {
		if name != failing {
			return nil
		}
		tried = append(tried, int(now/time.Second))
		return errValkey
	}
	for ; now < two*time.Minute; now += time.Second {
		w.cycle(at(now))
	}
	// Each wait is twice the last one, up to half a minute.
	want := []int{none}
	for next, wait := one, two; next < int(now/time.Second); next, wait = next+wait, min(two*wait, longest) {
		want = append(want, next)
	}
	if !slices.Equal(tried, want) {
		t.Errorf("tried at seconds %v, want %v", tried, want)
	}
	w.take(at(now), beat(at(now)))
	if got := w.pending(); got != two {
		t.Errorf("entries in the stream = %d, want both", got)
	}
	w.command = func(string) error { return nil }
	w.cycle(at(now + time.Minute))
	if scopes, lists, left := w.count(model.EntryScope), w.count(model.EntryStream), w.pending(); scopes != one || lists != one || left != none {
		t.Errorf("once Valkey answers: scopes = %d, lists = %d, left = %d, want one, one and none", scopes, lists, left)
	}
}

func TestEntriesThatCannotBeDeletedAreStoredOnce(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.send(first, listed())
	reads := none
	w.command = func(name string) error {
		if name == "xdel" {
			return errValkey
		}
		if name == "xrange" {
			reads++
		}
		return nil
	}
	w.cycle(t0)
	w.cycle(at(time.Second))
	if reads != one {
		t.Errorf("the stream was read %d times, want once until its entries are deleted", reads)
	}
	if got := w.pending(); got != two {
		t.Errorf("entries in the stream = %d, want both", got)
	}
	w.command = func(string) error { return nil }
	w.cycle(at(time.Minute))
	if scopes, lists, left := w.count(model.EntryScope), w.count(model.EntryStream), w.pending(); scopes != one || lists != one || left != none {
		t.Errorf("scopes = %d, lists = %d, left = %d, want one, one and none", scopes, lists, left)
	}
}

// waits tries again some times on a full disk: nothing may be told as stored, or grow.
func (w *world) waits(now time.Time, done chan error) {
	w.t.Helper()
	size := w.values.Size()
	for range hours {
		w.cycle(now)
	}
	select {
	case err := <-done:
		w.t.Fatalf("the events were told as stored: %v", err)
	default:
	}
	if got := w.values.Size(); got != size {
		w.t.Errorf("values grew from %d to %d bytes", size, got)
	}
	if w.pending() == none {
		w.t.Error("the stream was emptied")
	}
}

// Whichever append finds the ledger full, the batch waits there: nothing is told as stored, and nothing is stored twice.
// The ledger has pruned all it held by then, so only what comes after is left.
func TestAFullLedgerIsAGap(t *testing.T) {
	t.Parallel()
	const verdictAt = 15 * time.Minute
	cases := []struct {
		name          string
		fits, entries int
	}{{name: "for what came in", entries: one}, {name: "for the verdicts", fits: one}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			w.send(first, scope())
			w.send(first, listed())
			w.send(first, write(t0, v10, v11))
			w.take(t0, beat(t0))
			w.send(first, progress(at(verdictAt)))
			rec := write(at(verdictAt), v11, v12)
			rec = valued(rec)
			w.send(first, rec)
			appends := none
			w.used = func() int64 {
				if appends++; appends > c.fits {
					return noLimit
				}
				return none
			}
			ctx, done := w.offer([]model.Event{beat(at(verdictAt)), patch(at(verdictAt), alice, v11)})
			for !ctx.handed() {
				w.cycle(at(verdictAt))
			}
			w.waits(at(verdictAt), done)
			w.used = func() int64 { return none }
			end := at(verdictAt + time.Minute)
			w.finish(end, done)
			gaps := w.gaps(model.GapLedgerFull)
			if len(gaps) != one || !gaps[none].Start.Equal(t0) || !gaps[none].End.Equal(end) {
				t.Errorf("gaps = %+v, want one from %s to %s", gaps, t0, end)
			}
			if writes, events := w.count(model.EntryWrite), w.count(model.EntryAudit); writes != c.entries || events != c.entries {
				t.Errorf("writes = %d, events = %d, want %d each", writes, events, c.entries)
			}
			if n := w.pending(); n != none {
				t.Errorf("%d entries are left in the stream", n)
			}
			if n := w.count(model.EntryVerdict); n != one {
				t.Errorf("verdicts = %d, want the one on the first write", n)
			}
		})
	}
}

func TestALedgerFullFromTheStart(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.used = func() int64 { return noLimit }
	w.cycle(t0)
	w.used = func() int64 { return none }
	w.cycle(at(time.Minute))
	if gaps := w.gaps(model.GapLedgerFull); len(gaps) != one || !gaps[none].Start.Equal(t0) {
		t.Errorf("gaps = %+v, want one from %s", gaps, t0)
	}
}

func TestDowntimeIsAGap(t *testing.T) {
	t.Parallel()
	const back = time.Hour
	stop := at(time.Minute)
	ran := func(w *world) {
		w.open(t0)
		w.send(first, scope())
		w.cycle(t0)
		w.cycle(stop)
	}
	cases := []struct {
		name   string
		before func(w *world)
		start  time.Time
	}{
		{name: "never ran", before: func(*world) {}},
		{name: "only the genesis", before: func(w *world) {
			_, err := w.ledger.Append(t0, []model.Entry{{Type: model.EntryGenesis, Genesis: &model.Genesis{}}})
			w.must(err)
		}},
		{name: "ran", before: ran, start: stop},
		{name: "ran, and lost its journal", start: t0, before: func(w *world) {
			ran(w)
			w.must(os.Remove(filepath.Join(w.dir, journal)))
		}},
		{name: "ran without an audit input", before: func(w *world) {
			ran(w)
			w.cfg.Pairing.Live = false
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, t.TempDir())
			c.before(w)
			w.open(at(back))
			w.cycle(at(back + time.Minute))
			gaps := w.gaps(model.GapDowntime)
			if c.start.IsZero() {
				if len(gaps) != none {
					t.Errorf("gaps = %+v, want none", gaps)
				}
				return
			}
			if len(gaps) != one || !gaps[none].Start.Equal(c.start) || !gaps[none].End.Equal(at(back)) {
				t.Errorf("gaps = %+v, want one from %s to %s", gaps, c.start, at(back))
			}
		})
	}
}

func TestIndexIsSavedEveryHour(t *testing.T) {
	t.Parallel()
	for _, blocked := range []bool{false, true} {
		w := start(t)
		path := filepath.Join(w.dir, indexFile)
		if blocked {
			w.must(os.MkdirAll(path+".tmp", dirMode))
		}
		w.send(first, scope())
		w.send(first, listed())
		w.cycle(t0)
		w.cycle(at(time.Hour - time.Second))
		if _, err := os.Stat(path); err == nil {
			t.Error("the index was saved early")
		}
		w.take(at(time.Hour), beat(at(time.Hour)))
		for i := range hours {
			now := at(time.Duration(i+two) * time.Hour)
			w.send(first, progress(now))
			w.take(now, beat(now))
		}
		if _, err := os.Stat(path); (err == nil) == blocked {
			t.Errorf("blocked = %t: index file: %v", blocked, err)
		}
	}
}

// Pairing a late event reads the whole ledger, and so finds what is damaged in it.
func TestADamagedLedgerDoesNotStopTheConsumer(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.send(first, listed())
	w.take(t0, beat(t0))
	for i := range hours {
		now := at(time.Duration(i+one) * pace)
		w.send(first, progress(now))
		w.take(now, beat(now))
	}
	segment, err := os.OpenFile(filepath.Join(w.dir, ledgerDir, "segments", t0.Format("2006/01/2006-01-02")+".jsonl"), os.O_RDWR, fileMode)
	w.must(err)
	_, err = segment.WriteAt([]byte("#"), one)
	w.must(errors.Join(err, segment.Close()))
	now := at((hours + one) * pace)
	w.take(now, patch(at(time.Minute), alice, v10))
	found := w.gaps(model.GapDamaged)
	if len(found) != one || found[none].Lost == none || !found[none].Start.Equal(t0) {
		t.Errorf("gaps = %+v, want one from the damaged entry on", found)
	}
	if err := w.ledger.Verify(); !errors.Is(err, ledger.ErrRecorded) {
		t.Errorf(wantErr, err, ledger.ErrRecorded)
	}
}

func TestAFailingDiskStopsTheConsumer(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.take(t0, beat(t0))
	path := filepath.Join(w.dir, segment)
	w.must(errors.Join(os.Remove(path), os.Mkdir(path, dirMode)))
	now := at(hours * pace)
	w.send(first, progress(now))
	w.take(now, beat(now))
	_, done := w.offer([]model.Event{patch(at(time.Minute), alice, v10)})
	var err error
	for end := now.Add(time.Hour); err == nil; err = w.consumer.Cycle(t.Context(), end) {
		select {
		case <-done:
			t.Fatal("the late event was told as stored")
		default:
		}
	}
	if !errors.Is(err, syscall.EISDIR) {
		t.Errorf(wantErr, err, syscall.EISDIR)
	}
}

func TestOpenFails(t *testing.T) {
	t.Parallel()
	cases := map[string]func(w *world){
		"without a directory": func(w *world) { w.must(os.WriteFile(w.cfg.Dir, nil, fileMode)) },
		"without a journal":   func(w *world) { w.must(os.MkdirAll(filepath.Join(w.dir, journal), dirMode)) },
		"without a ledger":    func(w *world) { w.must(w.ledger.Close()) },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, t.TempDir())
			_, err := w.ledger.Append(t0, []model.Entry{{Type: model.EntryInput, Input: &model.Input{}}})
			w.must(err)
			breakIt(w)
			if _, err := consumer.Open(w.cfg, t0); err == nil {
				t.Error("the consumer opened")
			}
		})
	}
}

func (w *world) run(ctx context.Context) chan error {
	ended := make(chan error, one)
	go func() { ended <- w.consumer.Run(ctx) }()
	return ended
}

func TestRunEndsWithItsContext(t *testing.T) {
	t.Parallel()
	w := start(t)
	ctx, cancel := context.WithCancel(t.Context())
	w.send(first, scope())
	for i := range page + one {
		w.send(first, write(t0, strconv.Itoa(i), strconv.Itoa(i+one)))
	}
	ended := w.run(ctx)
	for i := range hours {
		w.must(w.consumer.Take(ctx, []model.Event{beat(at(time.Duration(i) * time.Second))}))
	}
	cancel()
	w.must(<-ended)
	if n := w.count(model.EntryWrite); n != page+one {
		t.Errorf("writes = %d, want %d", n, page+one)
	}
	if err := w.consumer.Take(t.Context(), nil); !errors.Is(err, consumer.ErrStopped) {
		t.Errorf("error after the end = %v, want %v", err, consumer.ErrStopped)
	}
}

func TestTakeEndsWithItsContext(t *testing.T) {
	t.Parallel()
	w := start(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := w.consumer.Take(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf(wantErr, err, context.Canceled)
	}
}

// While the disk is full, a source is told nothing until it gives up or the consumer ends.
func TestTakeWhileTheLedgerIsFull(t *testing.T) {
	t.Parallel()
	w := start(t)
	full := make(chan struct{}, page)
	w.used = func() int64 {
		full <- struct{}{}
		return noLimit
	}
	w.send(first, scope())
	runs, stop := context.WithCancel(t.Context())
	impatient, giveUp := context.WithCancel(t.Context())
	ctx, done := &watched{done: impatient.Done(), ready: make(chan struct{})}, make(chan error, one)
	go func() { done <- w.consumer.Take(ctx, []model.Event{beat(t0)}) }()
	<-ctx.ready
	for !ctx.handed() {
		w.cycle(t0)
	}
	outside, held := w.offer([]model.Event{beat(t0)})
	for len(full) > none {
		<-full
	}
	ended := w.run(runs)
	<-full
	for range turns {
		runtime.Gosched()
	}
	giveUp()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf(wantErr, err, context.Canceled)
	}
	stop()
	w.must(<-ended)
	if err := <-held; !errors.Is(err, consumer.ErrStopped) || outside.handed() {
		t.Errorf("error = %v, handed over = %t, want %v and events that stayed at their source", err, outside.handed(), consumer.ErrStopped)
	}
}

func TestEventsHandedOverAreRefusedWhenTheConsumerEnds(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.used = func() int64 { return noLimit }
	w.send(first, scope())
	ctx, done := w.offer([]model.Event{beat(t0)})
	for !ctx.handed() {
		w.cycle(t0)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	w.must(w.consumer.Run(ended))
	if err := <-done; !errors.Is(err, consumer.ErrStopped) {
		t.Errorf(wantErr, err, consumer.ErrStopped)
	}
}

// A large import must not keep the records of the watch waiting.
func TestACycleTakesOnlySoManyEvents(t *testing.T) {
	t.Parallel()
	const most = 10_000
	w := start(t)
	events := make([]model.Event, most)
	for i := range events {
		events[i] = beat(at(time.Duration(i) * time.Millisecond))
	}
	big, bigDone := w.offer(events)
	small, smallDone := w.offer([]model.Event{beat(at(time.Minute))})
	for !big.handed() {
		w.cycle(t0)
	}
	w.finish(t0, bigDone)
	w.finish(t0, smallDone)
	if !small.handed() {
		t.Error("the other events were never taken")
	}
}

func TestSessionsCountTowardTheEventsOfACycle(t *testing.T) {
	t.Parallel()
	const most = 10_000
	w := start(t)
	events := make([]model.Event, most)
	for i := range events {
		events[i] = session(fmt.Sprintf("exec-%d", i), alice, namespace, t0)
	}
	_, bigDone := w.offer(events)
	_, smallDone := w.offer([]model.Event{session("last", alice, namespace, t0)})
	n := none
	for ; n == none; n = w.count(model.EntryAccess) {
		w.cycle(t0)
	}
	if n != most && n != one {
		t.Errorf("one cycle took %d sessions, want %d", n, most)
	}
	w.finish(t0, bigDone)
	w.finish(t0, smallDone)
}

func TestRunEndsOnAnErrorItCannotMend(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.must(w.ledger.Close())
	if err := w.consumer.Run(t.Context()); !errors.Is(err, ledger.ErrClosed) {
		t.Errorf(wantErr, err, ledger.ErrClosed)
	}
}
