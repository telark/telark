package pairing_test

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	// The first runs one world again, the second sets how many a run has.
	envSeed   = "TELARK_PAIRING_SEED"
	envWorlds = "TELARK_PAIRING_WORLDS"

	worlds   = 80
	busy     = 20 * time.Minute
	quiet    = 3 * time.Hour
	replicas = 2
	things   = 3
	inThree  = 3
	inTen    = 10
	decimal  = 10
	wide     = 64

	slow     = 3 * time.Second
	slowest  = 8 * time.Minute
	progress = 30 * time.Second
)

// change is what really happened to an object.
type change struct {
	at      time.Duration
	write   releases.Write
	version int
	// told is set once a producer's record of it arrived, by the time that producer was first heard of; user once its audit event did.
	told  bool
	heard time.Duration
	user  string
}

type world struct {
	gapCase

	changes []change
	// known are the objects a producer ever told of, or listed: one cut off in the middle of its list has shown nothing.
	known map[string]bool
	// first is when the first list was made that arrived: nothing before it counts as missed.
	first, arrived time.Duration
	lists          []told
}

type dice struct{ *rand.PCG }

func (d dice) part() float64 { return float64(d.Uint64()) / math.MaxUint64 }

func (d dice) IntN(n int) int { return int(d.part() * float64(n)) }

func (d dice) between(low, high time.Duration) time.Duration {
	return low + time.Duration(d.part()*float64(high-low))
}

func newWorld(r dice) *world {
	w := &world{arrived: quiet, gapCase: gapCase{whole: true, until: map[string]time.Duration{}}, known: map[string]bool{}}
	now := map[string]releases.Write{}
	for at := r.between(time.Second, often); at < busy; at += r.between(time.Second, often+often) {
		w.change(r, now, at)
	}
	for replica := range replicas {
		w.watch(r, replica)
	}
	for i := range w.changes {
		w.audit(r, &w.changes[i])
	}
	slices.SortStableFunc(w.records, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
	slices.SortStableFunc(w.heard, func(a, b heard) int { return cmp.Compare(a.at, b.at) })
	return w
}

func (w *world) change(r dice, now map[string]releases.Write, at time.Duration) {
	version := len(w.changes) + one
	in := releases.Write{Name: "item-" + strconv.Itoa(r.IntN(things)), Version: strconv.Itoa(version)}
	old, exists := now[in.Name]
	in.UID, in.Previous = old.UID, old.Version
	switch {
	case !exists:
		in.UID, in.Event = "uid-"+in.Version, releases.EventAdded
	case r.IntN(four) == none:
		in.Event = releases.EventDeleted
	default:
		in.Event, in.StatusOnly = releases.EventModified, r.IntN(two) == none
	}
	now[in.Name] = in
	if in.Event == releases.EventDeleted {
		delete(now, in.Name)
	}
	w.changes = append(w.changes, change{at: at, write: in, version: version})
}

// audit tells who made a change: mostly at once, sometimes late or only once it needs a replay, and sometimes never.
func (w *world) audit(r dice, c *change) {
	late := r.between(none, slow)
	switch r.IntN(inTen) {
	case none:
		return
	case one:
		late = r.between(time.Minute, slowest)
	case two:
		late = r.between(busy, busy+busy)
	default:
		// It arrives at once.
	}
	c.user = []string{alice, bob, carol}[r.IntN(inThree)]
	in := model.Event{
		ID: "audit-" + c.write.Version, Input: model.InputWebhook, Verb: model.VerbPatch, Code: http.StatusOK, User: c.user, Manager: manager,
		Name: c.write.Name, Namespace: namespace, Policy: &model.Policy{Old: c.write.Previous, UID: c.write.UID},
		Received: after(c.at - step), Stage: after(c.at + step),
	}
	switch {
	case c.write.Event == releases.EventAdded:
		in.Verb, in.Code, in.Policy.Old = model.VerbCreate, http.StatusCreated, model.OldNone
	case c.write.Event == releases.EventDeleted:
		in.Verb = model.VerbDelete
	case c.write.StatusOnly:
		in.Subresource = model.SubStatus
	default:
		// It is a patch of the object itself.
	}
	w.heard = append(w.heard, heard{at: c.at + step + late, event: in})
}

// hears brings an event in, through a replay of the ledger once the engine let go of its time.
func (b *bench) hears(in model.Event, now time.Time) {
	in.Resource = b.resource
	if b.engine.Late(&in) {
		b.bring(true, now, in)
		return
	}
	b.feed(in)
}

func (b *bench) hearUntil(late []heard, at time.Duration) []heard {
	for ; len(late) > none && late[none].at <= at; late = late[one:] {
		b.hears(late[none].event, after(at))
	}
	return late
}

// watch lets one replica run, be killed or lose its watch, and come back, until the changes end.
func (w *world) watch(r dice, replica int) {
	start := time.Duration(replica) * r.between(none, 3*time.Minute)
	for life := none; start < busy; life++ {
		start = w.live(r, fmt.Sprintf("watch-%d.%d", replica, life), start)
	}
}

// live is one process of a replica. It returns when the next one starts.
func (w *world) live(r dice, name string, start time.Duration) time.Duration {
	delay, reason, since := r.between(time.Millisecond, time.Second), releases.OpenStart, time.Duration(none)
	var records []told
	for {
		end := start + r.between(often, 5*time.Minute)
		if end >= busy {
			end = quiet
		}
		records = append(records, w.list(r, name, reason, since, start)...)
		records = append(records, w.follow(name, start, end, delay)...)
		back := end + r.between(time.Second, 2*time.Minute)
		if end == quiet || back >= busy || r.IntN(inThree) > none {
			w.arrive(r, records, end)
			w.until[name] = end
			if end == quiet {
				w.until[name] = always
			}
			return min(back, max(busy-time.Second, end))
		}
		reason, since, start = releases.OpenRelist, end, back
	}
}

// list tells what is there, sometimes in several parts.
func (w *world) list(r dice, name, reason string, since, at time.Duration) []told {
	objects := w.at(at)
	var parts []told
	for len(objects) > one && r.IntN(two) == none {
		parts = append(parts, opens(name, reason, since, at, objects[none]))
		parts[len(parts)-one].rec.Last = false
		objects = objects[one:]
	}
	return append(parts, opens(name, reason, since, at, objects...))
}

func (w *world) at(when time.Duration) []releases.Object {
	shown := map[string]releases.Object{}
	for _, c := range w.changes {
		if c.at > when {
			break
		}
		shown[c.write.Name] = releases.Object{Name: c.write.Name, UID: c.write.UID, Version: c.write.Version}
		if c.write.Event == releases.EventDeleted {
			delete(shown, c.write.Name)
		}
	}
	objects := make([]releases.Object, none, len(shown))
	for _, o := range shown {
		objects = append(objects, o)
	}
	slices.SortFunc(objects, func(a, b releases.Object) int { return cmp.Compare(a.Name, b.Name) })
	return objects
}

func (w *world) follow(name string, from, to, delay time.Duration) []told {
	var records []told
	for _, c := range w.changes {
		if at := c.at + delay; c.at > from && at < to {
			records = append(records, wrote(name, at, c.write))
		}
	}
	for at := from + progress; at < to; at += progress {
		records = append(records, told{name: name, at: at, rec: releases.Record{Kind: releases.KindProgress,
			Through: []releases.StreamPos{{Resource: configMap, Namespace: namespace, Through: after(at)}}}})
	}
	slices.SortStableFunc(records, func(a, b told) int { return cmp.Compare(a.at, b.at) })
	return records
}

// arrive delivers the records of one process in their order, but at times all of them late. What waits when it is killed is lost.
func (w *world) arrive(r dice, records []told, killed time.Duration) {
	lag, last, first := r.between(none, 2*time.Second), time.Duration(none), time.Duration(none)
	var listed []releases.Object
	for _, rec := range records {
		if last = max(last, rec.at+lag); r.IntN(inTen*four) == none {
			last += r.between(time.Second, 2*time.Minute)
		}
		if last >= killed {
			return
		}
		rec.late = last - rec.at
		w.records = append(w.records, rec)
		if first == none {
			first = last
		}
		w.seen(&rec.rec, first)
		listed = append(listed, rec.rec.Objects...)
		if rec.rec.Last {
			for _, o := range listed {
				w.known[o.UID] = true
			}
			w.lists = append(w.lists, rec)
			if rec.at+rec.late < w.arrived {
				w.first, w.arrived = rec.at, rec.at+rec.late
			}
		}
	}
}

func (w *world) seen(rec *releases.Record, heard time.Duration) {
	if rec.Write != nil {
		w.known[rec.Write.UID] = true
		i := slices.IndexFunc(w.changes, func(c change) bool { return c.write.Version == rec.Write.Version })
		if c := &w.changes[i]; !c.told || heard < c.heard {
			c.told, c.heard = true, heard
		}
	}
}

// tells reports whether the gap says of a change that nobody saw it.
func (c change) tells(g model.Gap) bool {
	if g.Kind != model.GapObject || g.UID != c.write.UID {
		return false
	}
	if c.write.Event == releases.EventDeleted {
		return g.To == ""
	}
	from, _ := strconv.Atoi(g.From)
	to, err := strconv.Atoi(g.To)
	return from < c.version && (err != nil || c.version <= to)
}

// check holds what the ledger says against what happened.
func (w *world) check(t *testing.T, got result) {
	t.Helper()
	missed := slices.DeleteFunc(slices.Clone(w.changes), func(c change) bool { return c.told || !w.known[c.write.UID] || c.at < w.first })
	for _, c := range missed {
		if n := len(slices.DeleteFunc(slices.Clone(got.gaps), func(g model.Gap) bool { return !c.tells(g) })); n != one {
			t.Errorf("gaps that tell of %s %s@%s, missed at %s: %d, want 1", c.write.Event, c.write.UID, c.write.Version, c.at, n)
		}
	}
	for _, g := range got.gaps {
		if g.Kind == model.GapSequence {
			t.Errorf("a gap for records nobody lost: %+v", g)
		}
		if g.Kind == model.GapObject && !slices.ContainsFunc(missed, func(c change) bool { return c.tells(g) }) && !w.unheard(g) {
			t.Errorf("a gap for nothing missed: %s %s from %q to %q", g.Name, g.UID, g.From, g.To)
		}
	}
	for _, c := range w.changes {
		w.judged(t, got, c)
	}
}

// unheard reports a gap told before the one producer that saw the change was heard of at all: its first list was still on the
// way. Nobody can know then that it watches, and a gap is never taken back.
func (w *world) unheard(g model.Gap) bool {
	list := slices.IndexFunc(w.lists, func(l told) bool { return after(l.at).Equal(g.End) })
	return slices.ContainsFunc(w.changes, func(c change) bool {
		return c.told && c.tells(g) && c.heard > w.lists[list].at+w.lists[list].late
	})
}

func (w *world) judged(t *testing.T, got result, c change) {
	t.Helper()
	row := c.write.UID + "@" + c.write.Version
	v := got.verdicts[row]
	if v.Outcome == model.OutcomeWithdrawn {
		v = model.Verdict{}
	}
	if v.Author != "" && v.Author != c.user {
		t.Errorf("row %s names %q, but it was %q", row, v.Author, c.user)
	}
	if !c.told {
		// The request that replaced a version proves it existed, which is news unless a gap names the version.
		if v.Outcome != "" && v.Author == "" && len(v.Candidates) == none && slices.ContainsFunc(got.gaps, c.namedBy) {
			t.Errorf("row %s tells again of what the gap of its object tells, and names nobody", row)
		}
		return
	}
	want := model.OutcomeAuditGap
	if c.user != "" {
		want = model.OutcomeProven
	}
	if v.Outcome != want && !w.uncertain(c, v) {
		t.Errorf("row %s = %q, want %s", row, v.Outcome, want)
	}
}

func (c change) namedBy(g model.Gap) bool {
	return g.UID == c.write.UID && (g.To == c.write.Version || g.From == c.write.Version)
}

// uncertain allows a status write no row, since it is counted, and nobody's name where the watch missed a version before: a
// request for that one may have made this one too.
func (w *world) uncertain(c change, v model.Verdict) bool {
	counted := v.Outcome == "" && c.write.StatusOnly
	return counted && c.user != "" || (counted || v.Outcome == model.OutcomeApproximate && v.Author == "") && w.missedBefore(c)
}

func (w *world) missedBefore(c change) bool {
	return slices.ContainsFunc(w.changes[:c.version-one], func(old change) bool { return old.write.UID == c.write.UID && !old.told })
}

// counted puts a status write whose late event explained it with those that were only counted: a restarted exporter waits
// longer before it judges, so the event may be in time there. One with a row and in a count still shows as one too many.
func (w *world) counted(r result) result {
	r.verdicts = maps.Clone(r.verdicts)
	// Which request has the row of a version nobody saw changes as events come in, and those come at another time after a
	// restart. check holds these rows against what happened, so only their number may differ.
	maps.DeleteFunc(r.verdicts, func(_ string, v model.Verdict) bool { return v.Outcome == model.OutcomeWatchGap })
	r.told = slices.DeleteFunc(r.told, func(outcome string) bool {
		return outcome == model.OutcomeWatchGap || outcome == model.OutcomeWithdrawn
	})
	for _, c := range w.changes {
		row := c.write.UID + "@" + c.write.Version
		if v := r.verdicts[row]; c.told && c.write.StatusOnly && (v.Outcome == model.OutcomeProven || v.Outcome == model.OutcomeApproximate) {
			delete(r.verdicts, row)
			r.counts++
		}
	}
	return r
}

func seedRange(t *testing.T) (first, end uint64) {
	number := func(name string, otherwise uint64) uint64 {
		text := os.Getenv(name)
		if text == "" {
			return otherwise
		}
		n, err := strconv.ParseUint(text, decimal, wide)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return n
	}
	if os.Getenv(envSeed) != "" {
		first = number(envSeed, none)
		return first, first + one
	}
	first = uint64(time.Now().UnixNano())
	return first, first + number(envWorlds, worlds)
}

func (d dice) restarts() restarts {
	again := restarts{torn: d.IntN(two) == none, indexed: d.IntN(two) == none}
	for range one + d.IntN(four) {
		tick := one + d.IntN(int(busy/often))
		again.ticks = append(again.ticks, tick, tick+one+d.IntN(four))
	}
	return again
}

// The ledger tells of every change once and of nothing else, however late records and events arrive, and says the same with
// the exporter started again at any time.
func TestRandomWatchAcrossRestarts(t *testing.T) {
	first, end := seedRange(t)
	for seed := first; seed < end; seed++ {
		t.Run(strconv.FormatUint(seed, decimal), func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("run it again with %s=%d", envSeed, seed)
				}
			})
			r := dice{rand.NewPCG(seed, seed)}
			w := newWorld(r)
			plain := w.run(often)
			w.check(t, plain)
			for range four {
				again := r.restarts()
				t.Run(again.String(), func(t *testing.T) {
					got := w.runWith(often, again)
					w.check(t, got)
					sameLedger(t, w.counted(got), w.counted(plain))
				})
			}
		})
	}
}
