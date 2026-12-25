package pairing_test

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	// In every gap case the watch stops at one time and is back at the other.
	stopped = 5 * time.Minute
	back    = 9 * time.Minute
	during  = 7 * time.Minute
	always  = 30 * day

	settled = 30 * time.Minute

	lostRecords = 3
)

// told is what a producer tells at a time after the start, once it lost some records before.
type told struct {
	name string
	at   time.Duration
	lost uint64
	rec  releases.Record
	// late is how long the record took to arrive.
	late time.Duration
}

// gapCase starts with the object at version 10, in the list of each producer that watches from the start.
type gapCase struct {
	name string
	// until is how long each producer watches; one with no entry never does.
	until   map[string]time.Duration
	records []told
	events  []model.Event
	gaps    []model.Gap
	rows    []want
	// whole records hold all a producer tells, in the order they arrive; heard are audit events by the time they do.
	whole bool
	// joins is a namespace left out until a producer says otherwise.
	joins bool
	heard []heard
}

type heard struct {
	at    time.Duration
	event model.Event
}

func after(d time.Duration) time.Time { return t0.Add(d) }

func opens(name, reason string, since, at time.Duration, objects ...releases.Object) told {
	rec := releases.Record{Kind: releases.KindOpen, Reason: reason, Since: after(since), Last: true, Objects: objects}
	if reason == releases.OpenStart {
		rec.Since = time.Time{}
	}
	return told{name: name, at: at, rec: rec}
}

func wrote(name string, at time.Duration, w releases.Write) told {
	return told{name: name, at: at, rec: releases.Record{Kind: releases.KindWrite, Write: &w}}
}

func object(uid, version string) releases.Object {
	return releases.Object{Name: objName, UID: uid, Version: version}
}

func streamGap(kind, name string, start, end time.Duration) model.Gap {
	return model.Gap{Kind: kind, Producer: name, Resource: configMap, Namespace: namespace, Start: after(start), End: after(end)}
}

func objectGap(uid, from, to string) model.Gap {
	return model.Gap{Kind: model.GapObject, Resource: configMap, Namespace: namespace, Name: objName, UID: uid, From: from, To: to,
		Start: after(stopped), End: after(back)}
}

func lostGap(name string, start, end time.Duration) model.Gap {
	return model.Gap{Kind: model.GapSequence, Producer: name, Start: after(start), End: after(end), Lost: lostRecords}
}

// comes reports a producer whose first list is one of the records.
func (c gapCase) comes(name string) bool {
	return slices.ContainsFunc(c.records, func(r told) bool {
		return r.name == name && (r.rec.Reason == releases.OpenStart || r.rec.Reason == releases.OpenNamespace)
	})
}

func (c gapCase) leftOut() []string {
	if c.joins {
		return []string{namespace}
	}
	return nil
}

// timeline adds the progress each producer tells every minute, but while its own watch is down.
func (c gapCase) timeline(end time.Duration) []told {
	all := slices.Clone(c.records)
	if c.whole {
		return all
	}
	for name, until := range c.until {
		for at := time.Duration(none); at <= min(until, end); at += time.Minute {
			down := slices.ContainsFunc(c.records, func(r told) bool {
				return r.name == name && r.rec.Kind == releases.KindOpen && at < r.at && after(at).After(r.rec.Since)
			})
			if !down {
				all = append(all, told{name: name, at: at, rec: releases.Record{Kind: releases.KindProgress,
					Through: []releases.StreamPos{{Resource: configMap, Namespace: namespace, Through: after(at)}}}})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
	return all
}

// stride is the time to the next tick. Once settled, every restart is over and little comes in anymore.
func stride(step, at time.Duration) time.Duration {
	if at < settled {
		return step
	}
	return max(step, time.Minute)
}

func (c gapCase) run(step time.Duration) result { return c.runWith(step, restarts{}) }

func (c gapCase) runWith(step time.Duration, at restarts) result {
	b := &bench{engine: pairing.New(pairing.Defaults(true), t0), resource: configMap, seqs: map[string]uint64{}, when: map[model.Gap]time.Time{}}
	b.scope(c.leftOut()...)
	for _, name := range []string{producer, other} {
		if _, watches := c.until[name]; watches && !c.comes(name) {
			b.list(name, releases.OpenStart, time.Time{}, t0, true, listedObject())
		}
	}
	end := max(3*time.Hour, 3*step)
	records, events, late := c.timeline(end), c.events, c.heard
	b.disk.restarts = at
	for at := time.Duration(none); at <= end; at += stride(step, at) {
		b.beat(after(at))
		for ; len(events) > none && !events[none].Stage.After(after(at)); events = events[one:] {
			b.feed(events[none])
		}
		late = b.hearUntil(late, at)
		for ; len(records) > none && records[none].at+records[none].late <= at; records = records[one:] {
			r := records[none]
			r.rec.At = after(r.at)
			b.seqs[r.name] += r.lost
			b.recordOf(r.name, &r.rec, r.rec.Write == nil || !r.rec.Write.StatusOnly)
		}
		b.tick(after(at))
	}
	for name := range c.until {
		if c.until[name] == always {
			b.watching = append(b.watching, name)
		}
	}
	b.rest(after(end))
	got := collect(b.out)
	got.when = b.when
	return got
}

func TestGapTable(t *testing.T) {
	order := func(a, b model.Gap) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Producer, b.Producer), cmp.Compare(a.UID, b.UID), cmp.Compare(b.Lost, a.Lost))
	}
	for _, step := range []time.Duration{time.Minute, time.Hour, day} {
		for _, c := range allGapCases() {
			t.Run(step.String()+"/"+c.name, func(t *testing.T) {
				got := c.run(step)
				slices.SortFunc(got.gaps, order)
				slices.SortFunc(c.gaps, order)
				if !slices.Equal(got.gaps, c.gaps) {
					t.Errorf("gaps = %+v\nwant   %+v", got.gaps, c.gaps)
				}
				if len(got.told) != len(c.rows) {
					t.Errorf("outcomes = %v, want %d", got.told, len(c.rows))
				}
				for _, w := range c.rows {
					matches(t, got.verdicts[w.row], w)
				}
			})
		}
	}
}

func alone() map[string]time.Duration { return map[string]time.Duration{producer: always} }

func both() map[string]time.Duration {
	return map[string]time.Duration{producer: always, other: always}
}

func relistCases() []gapCase {
	relisted := func(objects ...releases.Object) []told {
		return []told{opens(producer, releases.OpenRelist, stopped, back, objects...)}
	}
	period := streamGap(model.GapRelist, producer, stopped, back)
	first := opens(producer, releases.OpenRelist, stopped, back, object(objUID, v10))
	first.rec.Last = false
	first.rec.Objects = append(first.rec.Objects, releases.Object{Name: firstName, UID: newUID, Version: v20})
	return []gapCase{
		{name: "relist/a watch that never stopped opens none", until: alone()},
		{name: "relist/no object changed: only the period is a gap", until: alone(), records: relisted(object(objUID, v10)),
			gaps: []model.Gap{period}},
		{name: "relist/an object changed", until: alone(), records: relisted(object(objUID, v12)),
			gaps: []model.Gap{period, objectGap(objUID, v10, v12)}},
		{name: "relist/an object went", until: alone(), records: relisted(), gaps: []model.Gap{period, objectGap(objUID, v10, "")}},
		{name: "relist/an object was replaced", until: alone(), records: relisted(object(newUID, v20)),
			gaps: []model.Gap{period, objectGap(objUID, v10, ""), objectGap(newUID, "", v20)}},
		{name: "relist/an object written since the list is compared as listed", until: alone(),
			records: append(relisted(object(objUID, v10)), wrote(producer, back+time.Second, modified(v10, v11))),
			gaps:    []model.Gap{period}, rows: []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "relist/a change is told though a write followed the list", until: alone(),
			records: append(relisted(object(objUID, v11)), wrote(producer, back+time.Second, modified(v11, v12))),
			gaps:    []model.Gap{period, objectGap(objUID, v10, v11)}, rows: []want{{row: row12, outcome: model.OutcomeAuditGap}}},
		{name: "relist/an object that went is told though a new one followed the list", until: alone(),
			records: append(relisted(), wrote(producer, back+time.Second, recreated())),
			gaps:    []model.Gap{period, objectGap(objUID, v10, "")}, rows: []want{{row: row20, outcome: model.OutcomeAuditGap}}},
		{name: "relist/a deletion after the list is not told again by the next one", until: alone(),
			records: append(relisted(object(objUID, v11)), wrote(producer, back+time.Second, deleted(v11)),
				opens(producer, releases.OpenRelist, two*back, two*back+time.Minute)),
			gaps: []model.Gap{period, streamGap(model.GapRelist, producer, two*back, two*back+time.Minute), objectGap(objUID, v10, v11)},
			rows: []want{{row: row12, outcome: model.OutcomeAuditGap}}},
		{name: "relist/a list in two parts is one list", until: alone(),
			records: []told{first, opens(producer, releases.OpenRelist, stopped, back)},
			gaps: []model.Gap{period, {Kind: model.GapObject, Resource: configMap, Namespace: namespace, Name: firstName, UID: newUID, To: v20,
				Start: after(stopped), End: after(back)}}},
		{name: "relist/resumed from another version", until: alone(),
			records: []told{opens(producer, releases.OpenJump, stopped, back, object(objUID, v12))},
			gaps:    []model.Gap{period, objectGap(objUID, v10, v12)}},
	}
}

// Another producer cancels a gap only if it watched all of it, with no record missing.
func sharedWatchCases() []gapCase {
	relisted := opens(producer, releases.OpenRelist, stopped, back, object(objUID, v11))
	change := wrote(other, during, modified(v10, v11, releases.Manager{Name: manager, Time: after(during).Add(-time.Second), Bumped: true}))
	byAlice := ev(eventA, alice, model.VerbPatch, pol(v10, objUID), at(6*perMinute-two))
	seen := []want{{row: row11, outcome: model.OutcomeProven, author: alice}}
	period := streamGap(model.GapRelist, producer, stopped, back)
	late := change
	late.lost = lostRecords
	hole := func(at time.Duration) told {
		return told{name: other, at: at, lost: lostRecords, rec: releases.Record{Kind: releases.KindPolicy}}
	}
	return []gapCase{
		{name: "two producers/the other one saw it all", until: both(), records: []told{change, relisted},
			events: []model.Event{byAlice}, rows: seen},
		{name: "two producers/the other one lost records before", until: both(), records: []told{hole(two * time.Minute), change, relisted},
			events: []model.Event{byAlice}, rows: seen, gaps: []model.Gap{lostGap(other, time.Minute, two*time.Minute)}},
		{name: "two producers/the other one lost records meanwhile", until: both(), records: []told{late, relisted},
			events: []model.Event{byAlice}, rows: seen, gaps: []model.Gap{period, lostGap(other, during-time.Minute, during)}},
		{name: "two producers/the other one lost records later", until: both(), records: []told{change, relisted, hole(two * back)},
			events: []model.Event{byAlice}, rows: seen, gaps: []model.Gap{lostGap(other, two*back-time.Minute, two*back)}},
		{name: "two producers/the other one was listed again later", until: both(),
			records: []told{change, relisted, opens(other, releases.OpenRelist, two*back, two*back+time.Minute, object(objUID, v11))},
			events:  []model.Event{byAlice}, rows: seen},
		{name: "two producers/the other one saw the object go", until: both(),
			records: []told{wrote(other, during, deleted(v10)), opens(producer, releases.OpenRelist, stopped, back)},
			rows:    []want{{row: row12, outcome: model.OutcomeAuditGap}}},
		{name: "two producers/the other one stopped meanwhile", until: map[string]time.Duration{producer: always, other: during},
			records: []told{relisted}, gaps: []model.Gap{period, objectGap(objUID, v10, v11)}},
		{name: "two producers/the other one ended meanwhile", until: map[string]time.Duration{producer: always, other: during},
			records: []told{{name: other, at: during, rec: releases.Record{Kind: releases.KindClose}}, relisted},
			gaps:    []model.Gap{period, objectGap(objUID, v10, v11)}},
		{name: "two producers/both stopped", until: both(),
			records: []told{relisted, opens(other, releases.OpenRelist, stopped, back, object(objUID, v11))},
			gaps:    []model.Gap{period, streamGap(model.GapRelist, other, stopped, back), objectGap(objUID, v10, v11)}},
	}
}

func restartCases() []gapCase {
	starts := func(objects ...releases.Object) []told {
		return []told{opens(other, releases.OpenStart, none, back, objects...)}
	}
	ended := told{name: producer, at: stopped, rec: releases.Record{Kind: releases.KindClose}}
	replaced := ended
	replaced.at = back + time.Minute
	until := func(end time.Duration) map[string]time.Duration {
		return map[string]time.Duration{producer: end, other: always}
	}
	period := streamGap(model.GapRestart, other, stopped, back)
	return []gapCase{
		{name: "restart/the first start ever misses nothing", until: map[string]time.Duration{other: always}, records: starts(listedObject())},
		{name: "restart/no object changed: only the period is a gap", until: until(stopped), records: starts(listedObject()),
			gaps: []model.Gap{period}},
		{name: "restart/an object changed", until: until(stopped), records: starts(object(objUID, v12)),
			gaps: []model.Gap{period, objectGap(objUID, v10, v12)}},
		{name: "restart/an object went", until: until(stopped), records: starts(), gaps: []model.Gap{period, objectGap(objUID, v10, "")}},
		{name: "restart/the old producer said it ended", until: until(stopped), records: append(starts(object(objUID, v12)), ended),
			gaps: []model.Gap{period, objectGap(objUID, v10, v12)}},
		{name: "restart/the old producer watched until the new one did", until: until(back + time.Minute),
			records: append(starts(listedObject()), replaced)},
	}
}

func lostCases() []gapCase {
	loss := told{name: producer, at: back, lost: lostRecords, rec: releases.Record{Kind: releases.KindLoss, Since: after(stopped)}}
	again := opens(producer, releases.OpenLost, stopped, back, object(objUID, v12))
	gone := releases.Object{Name: "gone", UID: newUID, Version: v10}
	part := opens(producer, releases.OpenRelist, stopped, back-time.Minute, gone)
	part.rec.Last = false
	went := objectGap(newUID, v10, "")
	went.Name = gone.Name
	return []gapCase{
		{name: "lost records/the producer says since when", until: alone(), records: []told{loss, again},
			gaps: []model.Gap{lostGap(producer, stopped, back), streamGap(model.GapSequence, producer, stopped, back), objectGap(objUID, v10, v12)}},
		{name: "lost records/a hole between two records", until: alone(),
			records: []told{{name: producer, at: back - time.Second, lost: lostRecords, rec: releases.Record{Kind: releases.KindPolicy}}},
			gaps:    []model.Gap{lostGap(producer, back-time.Minute, back-time.Second)}},
		{name: "lost records/the rest of a list, and an object of its first part went before the next one", until: alone(),
			records: []told{opens(producer, releases.OpenStart, none, none, gone, listedObject()), part, loss,
				opens(producer, releases.OpenRelist, stopped, back, listedObject())},
			gaps: []model.Gap{lostGap(producer, stopped, back), streamGap(model.GapRelist, producer, stopped, back), went}},
	}
}

func namespaceCases() []gapCase {
	create := func(uid string) model.Event {
		return ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, uid), at(5*perMinute))
	}
	listed := []told{opens(producer, releases.OpenNamespace, stopped, back, object(objUID, v10))}
	period := []model.Gap{streamGap(model.GapNamespace, producer, stopped, back)}
	return []gapCase{
		{name: "new namespace/what the first list shows is no change", until: alone(), records: listed, gaps: period},
		{name: "new namespace/a create the first list shows is no watch gap", until: alone(), records: listed,
			events: []model.Event{create(objUID)}, gaps: period},
		{name: "new namespace/a create the first list does not show", until: alone(), records: listed,
			events: []model.Event{create(newUID)}, gaps: period,
			rows: []want{{row: rowA, outcome: model.OutcomeWatchGap, author: alice, note: model.NoteUnwatched}}},
	}
}

// The list after a gap shows the version a request inside the gap made: the audit log says who wrote it.
func listedVersionCases() []gapCase {
	relisted := func(objects ...releases.Object) []told {
		return []told{opens(producer, releases.OpenRelist, stopped, back, objects...)}
	}
	period := streamGap(model.GapRelist, producer, stopped, back)
	changed := []model.Gap{period, objectGap(objUID, v10, v11)}
	inside, later := at(5*perMinute), at(6*perMinute)
	named := func(row, author string, candidates ...string) want {
		return want{row: row, outcome: model.OutcomeWatchGap, author: author, candidates: candidates, note: model.NoteUnwatched}
	}
	put := ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11), inside)
	patch := ev(eventA, alice, model.VerbPatch, pol(v10, objUID), resp(objUID, v11), inside)
	seen := modified(v10, v11, releases.Manager{Name: manager, Time: after(during).Add(-time.Second), Bumped: true})
	return []gapCase{
		{name: "listed version/a PUT with version", until: alone(), records: relisted(object(objUID, v11)), events: []model.Event{put},
			gaps: changed, rows: []want{named(row11, alice)}},
		{name: "listed version/a patch, policy on", until: alone(), records: relisted(object(objUID, v11)), events: []model.Event{patch},
			gaps: changed, rows: []want{named(row11, alice)}},
		{name: "listed version/two users, each named for their own", until: alone(), records: relisted(object(objUID, v12)),
			events: []model.Event{put, ev(eventB, bob, model.VerbUpdate, client(v11), resp(objUID, v12), later)},
			gaps:   []model.Gap{period, objectGap(objUID, v10, v12)}, rows: []want{named(row11, alice), named(row12, bob)}},
		{name: "listed version/a patch, policy off: only a candidate", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11), inside)},
			gaps:   changed, rows: []want{named(row11, "", alice)}},
		{name: "listed version/two patches, policy off: both are candidates", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{
				ev(eventA, alice, model.VerbPatch, resp(objUID, v11), inside), ev(eventB, bob, model.VerbPatch, resp(objUID, v11), later)},
			gaps: changed, rows: []want{named(row11, "", alice, bob)}},
		{name: "listed version/Metadata level, policy off: nobody", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{ev(eventA, alice, model.VerbPatch, inside)}, gaps: changed},
		{name: "listed version/a request that changed nothing: nobody", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v11), resp(objUID, v11), inside)}, gaps: changed},
		{name: "listed version/a deletion asked for again: nobody", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v11, objUID), resp(objUID, v11), marked(), inside)}, gaps: changed},
		{name: "listed version/a request after the list: nobody", until: alone(), records: relisted(object(objUID, v11)),
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11), at(12*perMinute))}, gaps: changed},
		{name: "listed version/a create", until: alone(),
			records: relisted(object(objUID, v10), releases.Object{Name: firstName, UID: newUID, Version: v20}),
			events:  []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless(), pol(model.OldNone, newUID), inside)},
			gaps: []model.Gap{period, {Kind: model.GapObject, Resource: configMap, Namespace: namespace, Name: firstName, UID: newUID, To: v20,
				Start: after(stopped), End: after(back)}}, rows: []want{named(rowA, alice)}},
		{name: "listed version/a named create", until: alone(), records: relisted(object(newUID, v20)),
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, newUID), inside)},
			gaps:   []model.Gap{period, objectGap(objUID, v10, ""), objectGap(newUID, "", v20)}, rows: []want{named(rowA, alice)}},
		{name: "listed version/the other producer saw it", until: both(),
			records: []told{wrote(other, during, seen), opens(producer, releases.OpenRelist, stopped, back, object(objUID, v11))},
			events:  []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID), resp(objUID, v11), at(6*perMinute-two))},
			rows:    []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
	}
}

// The gap is told long before its request arrives, and the row stays after what proved it is let go of.
func TestListedVersionWhenTheEventIsLate(t *testing.T) {
	for _, jump := range []time.Duration{time.Minute, time.Hour, day} {
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.move(after(stopped))
		b.tick(after(stopped))
		b.list(producer, releases.OpenRelist, after(stopped), after(back), true, object(objUID, v11))
		b.progress(after(back + two*time.Minute))
		b.tick(after(back + two*time.Minute))
		if got := collect(b.out); len(got.told) != none || len(got.gaps) != two {
			t.Fatalf("before the event: outcomes = %v, gaps = %v, want none and two", got.told, got.gaps)
		}
		b.feed(ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11), at(5*perMinute)))
		version := afterV11
		for now := after(back + 3*time.Minute); now.Before(after(4 * day)); now = now.Add(jump) {
			if version < busyUntil {
				b.write(modified(strconv.Itoa(version), strconv.Itoa(version+one)), now)
				version++
			}
			b.move(now)
			b.tick(now)
		}
		if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeWatchGap}) {
			t.Errorf("ticks of %s: outcomes = %v, want one watch gap", jump, got)
		}
		matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeWatchGap, author: alice, note: model.NoteUnwatched})
	}
}

// Each user who may have made the listed version stays named while their requests are let go of one after the other.
func TestCandidatesOfABusyObjectStay(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.move(after(stopped))
	b.tick(after(stopped))
	b.feed(ev(eventA, alice, model.VerbPatch, resp(objUID, v11), at(4*perMinute+two)),
		ev(eventB, bob, model.VerbPatch, resp(objUID, v11), at(7*perMinute)))
	b.list(producer, releases.OpenRelist, after(stopped), after(back), true, object(objUID, v11))
	for i := afterV12; i < busyUntil; i++ {
		now := after(back + time.Duration(i)*time.Minute)
		b.write(modified(strconv.Itoa(i-1), strconv.Itoa(i)), now)
		b.move(now)
		b.tick(now)
	}
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeWatchGap}) {
		t.Errorf("outcomes = %v, want one watch gap", got)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeWatchGap, candidates: []string{alice, bob}})
}

// The audit input is a gap only once a write waited for it in vain.
func TestSilentAuditInput(t *testing.T) {
	for _, jump := range []time.Duration{time.Minute, time.Hour, day} {
		for _, written := range []bool{false, true} {
			b := newBench(pairing.Defaults(true), configMap, listedObject())
			b.beat(base)
			if written {
				b.write(modified(v10, v11), base.Add(time.Minute))
			}
			resumed := base.Add(max(time.Hour, jump))
			for now := base; now.Before(resumed); now = now.Add(jump) {
				b.tick(now)
			}
			b.tick(resumed)
			b.beat(resumed)
			b.tick(resumed)
			var expected []model.Gap
			if written {
				expected = []model.Gap{{Kind: model.GapInput, Start: base, End: resumed}}
			}
			if got := collect(b.out).gaps; !slices.Equal(got, expected) {
				t.Errorf("ticks of %s, a write = %t: gaps = %+v, want %+v", jump, written, got, expected)
			}
		}
	}
}

// The other producer passed the request's end without showing a write, but not yet the end of the relist.
func TestRequestInsideAGapNotSettledYet(t *testing.T) {
	b := started(listedObject())
	b.list(producer, releases.OpenRelist, base, base.Add(stopped), true, listedObject())
	b.otherProgress(base.Add(two * time.Minute))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	now := base.Add(back)
	b.beat(now)
	b.progress(now)
	b.tick(now)
	got := collect(b.out)
	matches(t, got.verdicts[rowA], want{row: rowA, outcome: model.OutcomeWatchGap, author: alice, note: model.NoteUnwatched})
	if len(got.gaps) != none {
		t.Errorf(wantNone, got.gaps)
	}
}

// The watch never showed the deletion, but the audit log says who asked for it, whichever of them comes first.
func TestDeletionInsideAGapNamesWhoAsked(t *testing.T) {
	for _, late := range []bool{false, true} {
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.move(after(stopped))
		b.tick(after(stopped))
		request := ev(eventA, alice, model.VerbDelete, pol(v10, objUID), at(6*perMinute))
		if !late {
			b.feed(request)
		}
		b.list(producer, releases.OpenRelist, after(stopped), after(back), true)
		b.tick(after(back))
		if late {
			b.feed(request)
		}
		for now := after(back); now.Before(hoursClosed); now = now.Add(time.Minute) {
			b.move(now)
			b.tick(now)
		}
		got := collect(b.out)
		if len(got.told) != one {
			t.Errorf("request late = %t: rows = %v, want one", late, got.verdicts)
		}
		matches(t, got.verdicts[rowGone], want{row: rowGone, outcome: model.OutcomeWatchGap, author: alice, note: model.NoteUnwatched})
	}
}

// The other producer already told of a newer version, but the list is compared with what was known when it was made.
func TestListOlderThanWhatIsKnown(t *testing.T) {
	for _, seen := range []bool{false, true} {
		b := started(listedObject())
		var want []model.Gap
		if seen {
			b.otherWrite(modified(v10, v11), after(during))
		} else {
			want = append(want, objectGap(objUID, v10, v11))
		}
		b.otherWrite(modified(v11, v12), after(back+time.Second))
		b.list(producer, releases.OpenRelist, after(stopped), after(back), true, object(objUID, v11))
		b.otherProgress(after(two * back))
		b.progress(after(two * back))
		b.tick(after(two * back))
		if got := collect(b.out).gaps; !slices.Equal(got, want) {
			t.Errorf("the listed version was delivered = %t: gaps = %+v, want %+v", seen, got, want)
		}
	}
}

// So many losses are not kept one by one, yet none of them is forgotten.
func TestManyLossesStillKeepAGapOpen(t *testing.T) {
	const losses = 100
	b := started(listedObject())
	for i := range losses {
		b.seqs[other]++
		b.otherProgress(after(during + time.Duration(i)*time.Minute))
	}
	b.list(producer, releases.OpenRelist, after(stopped), after(back), true, listedObject())
	b.tick(after(day))
	period := streamGap(model.GapRelist, producer, stopped, back)
	if got := collect(b.out).gaps; !slices.Contains(got, period) {
		t.Errorf("no gap for %+v", period)
	}
}

// Really one replica lists, and the object is made or deleted half a second later. The clock of the other one, which saw that too, is
// behind: its record seems to come before the list.
func TestClocksApartOpenNoFalseGap(t *testing.T) {
	made := releases.Write{Name: objName, UID: objUID, Version: v10, Event: releases.EventAdded}
	for name, c := range map[string]struct {
		change releases.Write
		listed []releases.Object
	}{"made": {change: made}, "deleted": {change: deleted(v10), listed: []releases.Object{listedObject()}}} {
		for _, r := range []struct{ behind, late time.Duration }{{}, {behind: time.Second}, {behind: apart}, {behind: apart, late: stopped}} {
			t.Run(name+"/"+r.behind.String()+"/the other one late by "+r.late.String(), func(t *testing.T) {
				const end, changed = two * time.Hour, back + 5*step
				behind, last := r.behind, wrote(other, changed+step, c.change)
				last.late = r.late
				first := wrote(producer, changed-behind, c.change)
				first.late = behind
				world := gapCase{whole: true, until: both(), records: slices.Concat([]told{
					opens(producer, releases.OpenStart, none, none, c.listed...), opens(other, releases.OpenStart, none, none, c.listed...),
					first, opens(other, releases.OpenRelist, stopped, back, c.listed...), last,
				}, goesOn(producer, progress, end, none), goesOn(other, back+progress, end, r.late))}
				slices.SortStableFunc(world.records, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
				if got := world.run(often).gaps; len(got) != none {
					t.Errorf(wantNone, got)
				}
			})
		}
	}
}

// Only the slow producer saw an object, and the records that say it is gone for sure are held up for longer than a state is kept.
func TestStateWaitsForTheRecordsThatJudgeIt(t *testing.T) {
	const slow, held, end = 4 * time.Minute, 12 * time.Minute, two * time.Hour
	for _, until := range []time.Duration{settled, time.Hour} {
		later := goesOn(producer, back, end, none)
		for i := range later {
			if r := &later[i]; r.at > held && r.at < until {
				r.late = until - r.at
			}
		}
		opened := opens(other, releases.OpenStart, none, 6*time.Minute)
		seen := wrote(other, during, releases.Write{Name: objName, UID: objUID, Version: v10, Event: releases.EventAdded})
		opened.late, seen.late = slow, slow
		c := gapCase{whole: true, until: map[string]time.Duration{producer: always, other: during}, records: slices.Concat([]told{
			opens(producer, releases.OpenStart, none, none), opens(producer, releases.OpenRelist, stopped, back, object(newUID, v20)), opened, seen,
		}, later)}
		slices.SortStableFunc(c.records, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
		if got := c.run(often).gaps; !slices.ContainsFunc(got, func(g model.Gap) bool { return g.Kind == model.GapObject && g.UID == objUID }) {
			t.Errorf("records held until %s: no gap tells that the object went: %+v", until, got)
		}
	}
}

// The other producer stopped a second after the list by its own clock, which may well be before it: nobody surely watched all of it.
func TestAWatchThatEndsAroundTheListHidesNoGap(t *testing.T) {
	const end = two * time.Hour
	for _, over := range []time.Duration{time.Second, apart} {
		c := gapCase{whole: true, until: map[string]time.Duration{producer: always, other: back}, records: slices.Concat([]told{
			opens(producer, releases.OpenStart, none, none, listedObject()), opens(other, releases.OpenStart, none, none, listedObject()),
			opens(producer, releases.OpenRelist, stopped, back, listedObject()),
		}, goesOn(other, back+over, back+over+time.Second, none), goesOn(producer, back+progress, end, none))}
		slices.SortStableFunc(c.records, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
		want := []model.Gap{streamGap(model.GapRelist, producer, stopped, back)}
		if over == apart {
			want = nil
		}
		if got := c.run(often).gaps; !slices.Equal(got, want) {
			t.Errorf("stopped %s after the list: gaps = %+v, want %+v", over, got, want)
		}
	}
}
