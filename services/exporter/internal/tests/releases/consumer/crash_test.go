package consumer_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	pace = 5 * time.Minute
	hole = 2

	secretHash  = "h1"
	keylessHash = "h2"
	shell       = "exec-1"
	periods     = "keys/release-key-periods.json"
)

// What comes in at each step; at the others it is only progress.
const (
	atFirstLists = iota
	atToldTwice
	atStatus
	atUnpaired
	atHole
	atShortLoss
	atLate
	atLater
)

// The late events come long enough after their time to be late for an exporter that has just started again, too, and the last
// steps after the hour of the status-only writes is closed.
var minutes = []int{0, 5, 10, 15, 35, 45, 52, 58, 100, 110}

func timeOf(i int) time.Time { return at(time.Duration(minutes[i]) * time.Minute) }

// unseen is a request whose write no producer tells of.
func unseen() model.Event {
	return patch(timeOf(atUnpaired).Add(time.Second-time.Minute), alice, v14)
}

// step is what comes in between two cycles of a run: every kind of entry, and what no entry is written of.
func (w *world) step(i int) []model.Event {
	w.t.Helper()
	now := timeOf(i)
	seen := now.Add(-time.Minute)
	events := append(sessionsAt(i), beat(now))
	w.changeKey(i)
	switch i {
	case atFirstLists:
		w.send(first, scope())
		w.send(first, listed())
		w.send(second, listed())
	case atToldTwice:
		rec := write(seen, v10, v11)
		w.send(first, valued(rec))
		w.send(second, write(seen, v10, v11))
		events = append(events, patch(seen, alice, v10))
	case atStatus:
		w.send(first, status(seen, v11, v12))
		w.send(second, status(seen, v11, v12))
		w.send(first, status(seen.Add(time.Second), v12, v13))
		byBob := patch(seen, bob, v11)
		byBob.Subresource = model.SubStatus
		events = append(events, byBob)
	case atUnpaired:
		// Its event only comes with a file, long after.
		rec := valued(write(seen, v13, v14))
		rec.Write.Changes[none].New, rec.Values[none].Hash = keylessHash, keylessHash
		w.send(first, rec)
		events = append(events, unseen())
	case atHole:
		w.seqs[first] += hole
	case atLate, atLater:
		late := patch(timeOf(atUnpaired).Add(-time.Minute), alice, v13)
		late.ID, late.Input = fmt.Sprintf("late-%d", i), model.InputFile
		if i == atLater {
			late.Policy.Old = v12
			late.Received, late.Stage = late.Received.Add(-pace), late.Stage.Add(-pace)
		}
		events = append(events, late)
	default:
	}
	w.send(first, progress(now))
	w.send(second, progress(now))
	return events
}

// sessionsAt has one in an excluded namespace, one that comes again, and another one under its ID.
func sessionsAt(i int) []model.Event {
	started := session(shell, alice, namespace, timeOf(atToldTwice))
	switch i {
	case atToldTwice:
		return []model.Event{started, session("exec-2", bob, elsewhere, timeOf(i))}
	case atStatus:
		return []model.Event{started, session(shell, bob, namespace, timeOf(i))}
	default:
		return nil
	}
}

// changeKey takes the key away over two steps, then between two cycles, and in the end for good.
func (w *world) changeKey(i int) {
	w.t.Helper()
	if i == atStatus || i == atShortLoss || i == atLater {
		w.lose()
	}
	if i == atHole || i == atShortLoss {
		w.restore()
	}
}

// crash is the disk and the stream at one moment of a step. told is set once the source knows its events are stored.
type crash struct {
	name   string
	step   int
	files  map[string][]byte
	stream []string
	seqs   map[string]uint64
	events []model.Event
	told   bool
}

// play runs the steps, and copies everything at each boundary: the ledger asks for its size right before an append, and an
// entry is deleted right after the journal was stored.
func play(t *testing.T) (plain []string, crashes []crash) {
	w := start(t)
	var now crash
	var handed func() bool
	keep := func(name string, told bool) {
		now.files, now.stream, now.told = read(t, w.dir), w.stream(), told
		now.name = fmt.Sprintf("step %d/%d %s", now.step, len(crashes), name)
		crashes = append(crashes, now)
	}
	w.used = func() int64 {
		keep("before an append", false)
		return none
	}
	w.command = func(name string) error {
		if name != "xdel" {
			return nil
		}
		before, offered := now.files[journal], now.files[periods]
		keep("before the deletion", handed())
		// The journal is stored alone, and the periods after it: without both the disk is as it was after the last append.
		stored := now.files
		now.files = maps.Clone(stored)
		now.files[periods] = offered
		if offered == nil {
			delete(now.files, periods)
		}
		now.name = fmt.Sprintf("step %d/%d before the periods", now.step, len(crashes))
		crashes = append(crashes, now)
		now.files = maps.Clone(now.files)
		now.files[journal] = before
		if before == nil {
			delete(now.files, journal)
		}
		now.told, now.name = false, fmt.Sprintf("step %d/%d before the journal", now.step, len(crashes))
		crashes = append(crashes, now)
		now.files = stored
		return nil
	}
	for i := range minutes {
		now.step, now.events = i, w.step(i)
		now.seqs = maps.Clone(w.seqs)
		ctx, done := w.offer(now.events)
		handed = ctx.handed
		w.finish(timeOf(i), done)
	}
	w.used = func() int64 { return none }
	return w.facts(), crashes
}

func (w *world) stream() []string {
	w.t.Helper()
	left, err := w.valkey.Stream(releases.Stream)
	w.must(err)
	out := make([]string, none, len(left))
	for _, entry := range left {
		out = append(out, entry.Values[one])
	}
	return out
}

func (c crash) resume(t *testing.T) *world {
	w := newWorld(t, restored(t, c.files))
	w.seqs = maps.Clone(c.seqs)
	for _, entry := range c.stream {
		w.add(entry)
	}
	now := timeOf(c.step)
	w.open(now)
	if c.told {
		w.cycle(now)
	} else {
		w.take(now, c.events...)
	}
	for i := c.step + one; i < len(minutes); i++ {
		w.take(timeOf(i), w.step(i)...)
	}
	return w
}

func sessionsAndPeriods(t *testing.T, plain []string) {
	t.Helper()
	want := []string{
		"gap {Kind:reused-audit-id", "period value missing exact true ended false", "period value missing exact true ended false",
		"period value missing exact true ended true", "period value missing exact true ended true",
		"session " + shell + " " + alice, "session " + shell + " " + bob,
	}
	var got []string
	for _, line := range plain {
		if strings.HasPrefix(line, "gap {Kind:reused") {
			line, _, _ = strings.Cut(line, " Producer")
		} else if !strings.HasPrefix(line, "period") && !strings.HasPrefix(line, "session") {
			continue
		}
		got = append(got, line)
	}
	if !slices.Equal(got, want) {
		t.Errorf("sessions and periods = %q, want %q", got, want)
	}
}

func (w *world) sameAs(c crash, plain []string) {
	w.t.Helper()
	if got := w.facts(); !slices.Equal(got, plain) {
		w.t.Errorf("the ledger differs:\n%s", difference(got, plain))
	}
	if n := w.pending(); n != none {
		w.t.Errorf("%d entries are left in the stream", n)
	}
	if data, ok, err := w.values.Get(secretHash); err != nil || !ok || data.Data != "sealed" {
		w.t.Errorf("value = %+v, %t, %v", data, ok, err)
	}
	if _, stored, err := w.values.Get(keylessHash); err != nil || stored {
		w.t.Errorf("a value from the time without a key: stored %t, %v", stored, err)
	}
	if n := len(w.gaps(model.GapDowntime)); c.step > none && n != one {
		w.t.Errorf("downtime gaps = %d, want one", n)
	}
}

func TestACrashAnywhereChangesNothing(t *testing.T) {
	t.Parallel()
	plain, crashes := play(t)
	hidden := unseen()
	for _, part := range []string{
		"row u1@11 proven", "row u1@14 proven", "row audit:patch-14@" + pairing.EventID(&hidden) + " watch-gap",
		"gap {Kind:lost-records", "counted u1bobproven 1",
	} {
		if !slices.ContainsFunc(plain, func(line string) bool { return strings.HasPrefix(line, part) }) {
			t.Errorf("the run without a crash has no %q:\n%s", part, strings.Join(plain, "\n"))
		}
	}
	if own := slices.DeleteFunc(slices.Clone(plain), func(line string) bool { return !strings.HasPrefix(line, "record "+second) }); len(own) != one {
		t.Errorf("entries of the second producer = %v, want its list alone: the other one had told its writes", own)
	}
	sessionsAndPeriods(t, plain)
	for _, c := range crashes {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := c.resume(t)
			w.sameAs(c, plain)
		})
	}
}

// Pairing late events reads the whole ledger, so after the first one the next ones wait, stored.
func TestLateEventsAreGathered(t *testing.T) {
	t.Parallel()
	const row = uid + "@" + v13
	w := start(t)
	proven := func() bool {
		return slices.ContainsFunc(w.entries(), func(entry model.Entry) bool {
			return entry.Verdict != nil && entry.Verdict.Row == row && entry.Verdict.Outcome == model.OutcomeProven
		})
	}
	for i := range atLater + one {
		w.take(timeOf(i), w.step(i)...)
	}
	if proven() {
		t.Error("the second late event was paired at once")
	}
	w.take(timeOf(atLater+one), w.step(atLater+one)...)
	if !proven() {
		t.Error("the second late event was never paired")
	}
}
