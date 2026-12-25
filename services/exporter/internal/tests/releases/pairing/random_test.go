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
	// The first runs one world again, the second makes a long run of that many worlds, which also restarts every case in every mode.
	envSeed   = "TELARK_PAIRING_SEED"
	envWorlds = "TELARK_PAIRING_WORLDS"

	worlds   = 25
	busy     = 20 * time.Minute
	quiet    = 3 * time.Hour
	replicas = 2
	things   = 3
	inThree  = 3
	inTen    = 10
	decimal  = 10
	wide     = 64

	versionOf = "@"

	slow     = 3 * time.Second
	slowest  = 8 * time.Minute
	progress = 30 * time.Second
)

// change is what really happened to an object.
type change struct {
	at      time.Duration
	write   releases.Write
	version int
	// told is set once a producer's record of it arrived, by the time that watch was first heard of; user once its audit event did.
	told  bool
	heard time.Duration
	user  string
	// answered is set when its event has no policy key.
	answered bool
}

type world struct {
	gapCase

	twists  twists
	changes []change
	// known are the objects a producer ever told of, or listed: one cut off in the middle of its list has shown nothing.
	known map[string]bool
	// first is when the first list was made: nothing before it counts as missed. early is when the one was that arrived first.
	first, early, arrived time.Duration
	// holes are the times records were lost.
	holes int
}

// kept are worlds that once went wrong. Every run has them.
var kept = []uint64{1798044485344216030, 1798044812021955833, 1798044812021956049, 1798044812021957214, 1798044812021957352}

// twisted are the same for worlds with twists.
var twisted = []uint64{
	1798125401389194020, 1798134572928852016, 1798134965621547484, 1798134965621547320, 1798134965621547880, 1798134965621547249,
	1798134965621547650, 7000236, 7000317, 20001607, 20001823, 20000400, 20001307, 20001285, 9001094, 9000843, 9000689, 9002502,
	9000191, 9000770, 9002498, 31000903, 31001257, 31001660, 31001891, 50000051, 50001150, 77003496,
	99000696,
}

type dice struct{ *rand.PCG }

func (d dice) part() float64 { return float64(d.Uint64()) / math.MaxUint64 }

func (d dice) IntN(n int) int { return int(d.part() * float64(n)) }

func (d dice) between(low, high time.Duration) time.Duration {
	return low + time.Duration(d.part()*float64(high-low))
}

func newWorld(r dice, x twists) *world {
	w := &world{twists: x, first: quiet, arrived: quiet, known: map[string]bool{}}
	w.whole, w.joins, w.until = true, x.joins, map[string]time.Duration{}
	now := map[string]releases.Write{}
	for at := r.between(time.Second, often); at < busy; at += r.between(time.Second, often+often) {
		w.change(r, now, at)
	}
	for replica := range replicas {
		w.watch(r, replica)
	}
	for i := range w.changes {
		w.audit(r, &w.changes[i])
		w.idle(w.changes[i])
	}
	w.shift("watch-1.", x.skew)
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
		if !in.StatusOnly && version%two == none {
			in.Managers = []releases.Manager{rescaled()}
		}
	}
	w.twists.ending(&in, old, at)
	w.twists.moves(&in, at)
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
	case c.write.Terminating:
		// Whoever removes the last finalizer is answered with the version before.
		in.Gone, in.UID, in.Version, in.DeletedAt = true, c.write.UID, c.write.Previous, c.write.DeletedAt
	case c.write.DeleteStart:
		in.Verb, in.UID, in.Version, in.DeletedAt = model.VerbDelete, c.write.UID, c.write.Version, c.write.DeletedAt
	case c.write.Event == releases.EventDeleted:
		in.Verb = model.VerbDelete
		// Some kinds are answered with the object, at the version of its deletion.
		if c.version%two == none {
			in.UID, in.Version = c.write.UID, c.write.Version
		}
	case c.write.StatusOnly:
		in.Subresource = model.SubStatus
	case len(c.write.Managers) > none && c.write.Managers[none].Subresource == model.SubScale:
		in.Subresource, in.UID, in.Version = model.SubScale, c.write.UID, c.write.Version
	default:
		// It is a patch of the object itself.
	}
	w.twists.unkey(c, &in)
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
	records := w.twists.scoped(name, start)
	for {
		end := start + r.between(often, 5*time.Minute)
		if end >= busy {
			end = quiet
		}
		records = append(records, w.list(r, name, reason, since, start)...)
		records = append(records, w.follow(name, start, end, delay)...)
		back := end + r.between(time.Second, 2*time.Minute)
		if end == quiet || back >= busy || r.IntN(inThree) > none {
			w.arrive(r, w.lose(name, records), end)
			w.until[name] = end
			if end == quiet {
				w.until[name] = always
			}
			return min(back, max(busy-time.Second, end))
		}
		reason, since, start = releases.OpenRelist, end, back
		if left := w.twists.leave(name, end); left != nil {
			reason, since = releases.OpenStart, none
			records = slices.Concat(records, left, w.twists.scoped(name, back))
		}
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
		shown[c.write.Name] = releases.Object{Name: c.write.Name, UID: c.write.UID, Version: c.write.Version, Terminating: c.write.DeleteStart}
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
		switch {
		case rec.rec.Kind == releases.KindClose:
			// Until its next list a watch that ended is as unknown as one not heard of yet.
			first = none
		case first == none && rec.rec.Kind == releases.KindOpen:
			first = last
		default:
			// It is known already, or not again yet.
		}
		w.seen(&rec.rec, first)
		if rec.lost > none {
			w.holes++
		}
		listed = append(listed, rec.rec.Objects...)
		if rec.rec.Last {
			for _, o := range listed {
				w.known[o.UID] = true
			}
			w.first = min(w.first, rec.at)
			if last < w.arrived {
				w.early, w.arrived = rec.at, last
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
		n := len(slices.DeleteFunc(slices.Clone(got.gaps), func(g model.Gap) bool { return !c.tells(g) }))
		// Before the list that arrived first, only an earlier one that came in late can tell of an object.
		if n != one && (n > one || c.at >= w.early) {
			t.Errorf("gaps that tell of %s %s@%s, missed at %s: %d, want 1", c.write.Event, c.write.UID, c.write.Version, c.at, n)
		}
	}
	w.told(t, got, missed)
	for _, c := range w.changes {
		w.judged(t, got, c)
		if !c.told && c.at >= w.first && !slices.ContainsFunc(got.gaps, func(g model.Gap) bool { return g.Kind != model.GapObject && c.within(g) }) {
			t.Errorf("no gap of the stream around %s %s@%s, missed at %s", c.write.Event, c.write.UID, c.write.Version, c.at)
		}
	}
	w.grounded(t, got)
}

// told finds the gaps that tell of nothing that was missed.
func (w *world) told(t *testing.T, got result, missed []change) {
	t.Helper()
	holes := none
	for _, g := range got.gaps {
		if g.Kind == model.GapSequence && g.Resource == "" {
			holes++
		}
		if g.Kind == model.GapObject && !slices.ContainsFunc(missed, func(c change) bool { return c.tells(g) }) && !w.unheard(got, g) {
			t.Errorf("a gap for nothing missed: %s %s from %q to %q", g.Name, g.UID, g.From, g.To)
		}
	}
	if holes != w.holes {
		t.Errorf("gaps for lost records = %d, want %d", holes, w.holes)
	}
}

// within allows for the delay of a watch and for the clocks.
func (c change) within(g model.Gap) bool {
	const slack = time.Second + apart
	return !g.Start.After(after(c.at+slack)) && !g.End.Before(after(c.at-slack))
}

// grounded finds the rows of what never happened. An event of a change nobody saw has a row of its own.
func (w *world) grounded(t *testing.T, got result) {
	t.Helper()
	for row, v := range got.verdicts {
		if v.Outcome != model.OutcomeWithdrawn && !slices.ContainsFunc(w.changes, func(c change) bool { return c.rowOf(row, v) }) {
			t.Errorf("row %s = %q by %q, which is of no change", row, v.Outcome, v.Author)
		}
	}
}

func (c change) rowOf(row string, v model.Verdict) bool {
	own := "audit:audit-" + c.write.Version
	if deletes := c.write.DeleteStart || c.write.Event == releases.EventDeleted; row == own || deletes && row == c.write.UID+versionOf+"deleted" {
		return !c.told && v.Outcome == model.OutcomeWatchGap && (v.Author == "" || v.Author == c.user)
	}
	return row == c.write.UID+versionOf+c.write.Version
}

// unheard reports a gap told before anything came in of the one producer that saw the change: nobody can know then that it
// watches, and a gap is never taken back.
func (w *world) unheard(got result, g model.Gap) bool {
	return slices.ContainsFunc(w.changes, func(c change) bool { return c.told && c.tells(g) && after(c.heard).After(got.when[g]) })
}

func (w *world) judged(t *testing.T, got result, c change) {
	t.Helper()
	row := c.write.UID + versionOf + c.write.Version
	v := got.verdicts[row]
	if v.Outcome == model.OutcomeWithdrawn {
		v = model.Verdict{}
	}
	if v.Author != "" && v.Author != c.user {
		t.Errorf("row %s names %q, but it was %q", row, v.Author, c.user)
	}
	if !c.told {
		c.untold(t, got, v)
		return
	}
	want := model.OutcomeAuditGap
	switch {
	case c.write.Terminating:
		w.finished(t, c, v)
		return
	case c.user != "":
		want = model.OutcomeProven
	default:
		// Nobody is known to have made it.
	}
	if v.Outcome != want && !w.uncertain(c, v) {
		t.Errorf("row %s = %q, want %s", row, v.Outcome, want)
	}
}

// untold holds what the audit log says of a change nobody saw. A deletion has its own row, not one of its version.
func (c change) untold(t *testing.T, got result, v model.Verdict) {
	t.Helper()
	if v.Outcome != "" && c.write.Event == releases.EventDeleted {
		t.Errorf("row %s tells of a deletion as of a version", v.Row)
	}
	// The request that replaced a version proves it existed, which is news unless a gap names the version.
	if v.Outcome != "" && v.Author == "" && len(v.Candidates) == none && slices.ContainsFunc(got.gaps, c.namedBy) {
		t.Errorf("row %s tells again of what the gap of its object tells, and names nobody", v.Row)
	}
}

func (c change) namedBy(g model.Gap) bool {
	return g.UID == c.write.UID && (g.To == c.write.Version || g.From == c.write.Version)
}

// uncertain allows a status write no row, since it is counted, and nobody's name where the watch missed a version before: a
// request for that one may have made this one too.
func (w *world) uncertain(c change, v model.Verdict) bool {
	counted := v.Outcome == "" && c.write.StatusOnly
	// The answer alone names a version, but a request that changed nothing gets the same one.
	if c.answered && v.Outcome == model.OutcomeApproximate {
		return true
	}
	return counted && c.user != "" || (counted || v.Outcome == model.OutcomeApproximate && v.Author == "") && w.missedBefore(c)
}

// finished holds a deletion that waited for a finalizer: whoever removed that is no more than a candidate, and only who asked for
// the deletion is its requester.
func (w *world) finished(t *testing.T, c change, v model.Verdict) {
	t.Helper()
	start := w.changes[slices.IndexFunc(w.changes, func(old change) bool { return old.write.UID == c.write.UID && old.write.DeleteStart })]
	if v.Author != "" || v.Requester != "" && v.Requester != start.user {
		t.Errorf("row %s: author %q for %q, asked for by %q", v.Row, v.Author, v.Requester, start.user)
	}
	if c.user != "" && v.Outcome != model.OutcomeApproximate || v.Outcome != model.OutcomeApproximate && v.Outcome != model.OutcomeAuditGap {
		t.Errorf("row %s@%s = %q, the end of a deletion by %q", c.write.UID, c.write.Version, v.Outcome, c.user)
	}
}

// askedBefore reports a request for a version of the object that nobody saw.
func (w *world) askedBefore(c change) bool {
	return slices.ContainsFunc(w.changes[:c.version-one], func(old change) bool {
		return old.write.UID == c.write.UID && !old.told && old.user != ""
	})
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
		row := c.write.UID + versionOf + c.write.Version
		v := r.verdicts[row]
		// Without its own event, a request for a version missed before may explain it or not, as judged allows.
		either := v.Outcome == model.OutcomeAuditGap && c.user == "" && w.askedBefore(c)
		if c.told && c.write.StatusOnly && (v.Outcome == model.OutcomeProven || v.Outcome == model.OutcomeApproximate || either) {
			delete(r.verdicts, row)
			r.counts++
		}
	}
	return r
}

func worldSeeds(t *testing.T) []uint64 {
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
		return []uint64{number(envSeed, none)}
	}
	all, first := slices.Concat(kept, twisted), uint64(time.Now().UnixNano())
	for i := range number(envWorlds, worlds) {
		all = append(all, first+i)
	}
	return all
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
	for _, seed := range worldSeeds(t) {
		t.Run(strconv.FormatUint(seed, decimal), func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("run it again with %s=%d", envSeed, seed)
				}
			})
			r := dice{rand.NewPCG(seed, seed)}
			w := newWorld(r, twist(seed))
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
