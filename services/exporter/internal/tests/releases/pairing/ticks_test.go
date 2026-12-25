package pairing_test

import (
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
	firstName  = "cart-b"
	secondName = "cart-a"
	day        = 24 * time.Hour
	seeds      = 25
	lcgFactor  = 6364136223846793005
	lcgShift   = 2
)

func isGap(outcome string) bool {
	return outcome == model.OutcomeAuditGap || outcome == model.OutcomeWatchGap
}

// checkAt also refuses a gap that a later entry took back: it was never true.
func checkAt(t *testing.T, c scenario, p pace) {
	t.Helper()
	got := runAt(c, p)
	if p.late {
		// The input was silent over the jump, and says so.
		got.gaps = slices.DeleteFunc(got.gaps, func(g model.Gap) bool { return g.Kind == model.GapInput })
	}
	check(t, got, c)
	expected := slices.ContainsFunc(c.want, func(w want) bool { return isGap(w.outcome) })
	if !expected && slices.ContainsFunc(got.told, isGap) {
		t.Errorf("a gap was told and taken back: %v", got.told)
	}
}

func TestCaseTableAfterAFarTick(t *testing.T) {
	for _, jump := range []time.Duration{time.Hour, day} {
		for _, late := range []bool{false, true} {
			name := jump.String() + "/received before"
			if late {
				name = jump.String() + "/received after"
			}
			for _, c := range allCases() {
				t.Run(name+"/"+c.name, func(t *testing.T) {
					checkAt(t, c, pace{next: func() time.Duration { return jump }, late: late})
				})
			}
		}
	}
}

// The watch records wait in their stream while the audit input goes on: what they still have to show is no watch gap.
func TestCaseTableWhenTheWatchIsLate(t *testing.T) {
	for _, jump := range []time.Duration{time.Hour, day} {
		for _, c := range allCases() {
			t.Run(jump.String()+"/"+c.name, func(t *testing.T) {
				checkAt(t, c, pace{next: func() time.Duration { return jump }, lateWatch: true})
			})
		}
	}
}

func TestCaseTableAtRandomTicks(t *testing.T) {
	next := uint64(none)
	for range seeds {
		for _, c := range allCases() {
			next++
			seed := next
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				random := func(n int) int {
					seed = seed*lcgFactor + one
					return int(seed>>lcgShift) % n
				}
				scale := []time.Duration{time.Second * 20, time.Minute, 10 * time.Minute, 5 * time.Hour}
				next := func() time.Duration {
					return time.Second + time.Duration(random(int(scale[random(len(scale))])))
				}
				checkAt(t, c, pace{next: next, late: random(2) == 0, lateWatch: random(2) == 0})
			})
		}
	}
}

func generatedCases() []scenario {
	first, second := created(objUID, v11), created(newUID, v20)
	first.Name, second.Name = firstName, secondName
	gone := deleted(v11)
	byAlice := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless())
	return []scenario{
		{name: "generateName/Meta policy off: two creates, each object takes the latest before it",
			writes: []releases.Write{first, second},
			events: []model.Event{byAlice, ev(eventB, bob, model.VerbCreate, code(http.StatusCreated), nameless(), at(afterSkew))},
			want: []want{
				{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}},
				{row: row20, outcome: model.OutcomeApproximate, candidates: []string{bob}},
			}},
		{name: "generateName/Meta policy off: one event for two objects, the later one is the gap",
			writes: []releases.Write{first, second}, events: []model.Event{byAlice},
			want: []want{
				{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}},
				{row: row20, outcome: model.OutcomeAuditGap},
			}},
		{name: "generateName/policy on: committed, but the request reported failure", writes: []releases.Write{created(objUID, v11)},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusServiceUnavailable), nameless(), pol(model.OldNone, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}, note: model.NoteFailedRequest}}},
		{name: "generateName/policy on: created and deleted at once is no watch gap",
			writes: []releases.Write{created(objUID, v11), gone},
			events: []model.Event{
				ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless(), pol(model.OldNone, objUID)),
				ev("a2", alice, model.VerbDelete, pol(v11, objUID), at(secondWrite)),
			},
			want: []want{
				{row: row11, outcome: model.OutcomeProven, author: alice},
				{row: row12, outcome: model.OutcomeProven, author: alice},
			}},
	}
}

// The deletion stays pending for hours: who asked for it is remembered after its events are let go of.
func TestRequesterOfALongDeletion(t *testing.T) {
	for _, relisted := range []bool{false, true} {
		c := finalizerCases()[none]
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.write(c.writes[none], base)
		b.feed(c.events[none])
		listedAt, finished := base.Add(time.Hour), base.Add(3*time.Hour)
		for now := base; now.Before(finished.Add(time.Hour)); now = now.Add(time.Minute) {
			if relisted && now.Equal(listedAt) {
				o := releases.Object{Name: objName, UID: objUID, Version: "11b", Terminating: true}
				b.record(&releases.Record{Kind: releases.KindOpen, At: now, Since: now.Add(-time.Minute), Reason: releases.OpenRelist,
					Last: true, Objects: []releases.Object{o}}, true)
			}
			if now.Equal(finished) {
				b.write(c.writes[1], finished)
			}
			b.move(now)
			b.tick(now)
		}
		matches(t, collect(b.out).verdicts[row12], want{row: row12, outcome: model.OutcomeAuditGap, requester: carol})
	}
}

func TestSenderClockAheadDoesNotHideASilentInput(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.beat(t0.Add(day))
	b.tick(base)
	b.write(modified(v10, v11), base.Add(time.Hour))
	b.tick(base.Add(two * time.Hour))
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeNotVerified}) {
		t.Errorf("outcomes = %v, want not-verified", got)
	}
}

func outcomes(b *bench, id string) []string {
	var told []string
	for _, entry := range b.out {
		if entry.Verdict != nil && shown(entry.Verdict.Row) == id {
			told = append(told, entry.Verdict.Outcome)
		}
	}
	return told
}

func listedObject() releases.Object {
	return releases.Object{Name: objName, UID: objUID, Version: v10}
}

func TestStoppedInputIsNotVerifiedUntilItMovesOn(t *testing.T) {
	for _, jump := range []time.Duration{time.Hour, day} {
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.beat(base)
		b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
		b.tick(t0.Add(jump))
		b.tick(t0.Add(jump + jump))
		if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeNotVerified}) {
			t.Fatalf("while the input is silent: outcomes = %v, want one not-verified", got)
		}
		b.beat(t0.Add(jump + jump))
		b.tick(t0.Add(jump + jump))
		if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeNotVerified, model.OutcomeAuditGap}) {
			t.Errorf("once the input moved on: outcomes = %v, want not-verified, then audit-gap", got)
		}
	}
}

// A sender may deliver a newer batch before an older one: nothing is refused before a tick judged it.
func TestOlderEventAfterANewerOneBeforeTheTick(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
	b.beat(t0.Add(day))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	b.tick(t0.Add(day))
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeProven}) {
		t.Errorf("outcomes = %v, want proven", got)
	}
}

// The first event ever says since when the input works, not the tick before it.
func TestWriteBeforeTheFirstEventIsNotVerified(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.write(modified(v10, v11, bumped("")), base)
	b.beat(t0.Add(time.Hour))
	b.tick(t0.Add(day))
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeNotVerified}) {
		t.Errorf("outcomes = %v, want not-verified", got)
	}
}

// What proved a gap is let go of long before the object rests: that takes nothing back.
func TestWatchGapOfABusyObjectStays(t *testing.T) {
	for name, first := range map[string]model.Event{
		"RR":   ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11)),
		"Meta": ev(eventA, alice, model.VerbPatch, pol(v10, objUID)),
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(pairing.Defaults(true), configMap, listedObject())
			b.beat(base)
			b.feed(first)
			for i := 12; i < 100; i++ {
				now := base.Add(time.Duration(i) * time.Minute)
				b.write(modified(strconv.Itoa(i-1), strconv.Itoa(i)), now)
				b.feed(ev("p"+strconv.Itoa(i), bob, model.VerbUpdate, client(strconv.Itoa(i-1)), resp(objUID, strconv.Itoa(i)), at(i*perMinute)))
				b.move(now)
				b.tick(now)
			}
			got := slices.DeleteFunc(collect(b.out).told, func(outcome string) bool { return outcome == model.OutcomeProven })
			if !slices.Equal(got, []string{model.OutcomeWatchGap}) {
				t.Errorf("outcomes that are not proven = %v, want one watch gap", got)
			}
		})
	}
}

func TestFinishedGroupDoesNotTakeTheNextOneWithIt(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.feed(ev("n1", alice, model.VerbPatch, resp(objUID, v10)))
	// The two events are judged at different ticks, so the group is queued twice when the first tick empties it.
	written, end := base.Add(31*time.Minute+30*time.Second), base.Add(time.Hour)
	for now := base; now.Before(end); now = now.Add(time.Minute) {
		if now.Equal(base.Add(13 * time.Minute)) {
			b.feed(ev("n2", alice, model.VerbPatch, resp(objUID, v10), at(12*perMinute)))
		}
		if now.After(written) && now.Before(written.Add(time.Minute)) {
			b.write(modified(v10, v11), written)
		}
		if now.After(written.Add(two*time.Minute)) && now.Before(written.Add(3*time.Minute)) {
			b.feed(ev(eventA, bob, model.VerbPatch, pol(v10, objUID), at(31*perMinute+295)))
		}
		b.move(now)
		b.tick(now)
	}
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeProven}) {
		t.Errorf("outcomes = %v, want proven", got)
	}
}

func TestEventDroppedByAFullEngineIsNoGap(t *testing.T) {
	opts := pairing.Defaults(true)
	opts.MaxKeys = two
	b := newBench(opts, configMap, listedObject())
	b.beat(base)
	// The watch often shows a write before its request ends.
	b.write(modified(v10, v11, bumped("")), base.Add(-time.Second))
	b.write(modified(v11, v12, bumped("")), base.Add(10*time.Minute))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	b.beat(t0.Add(time.Hour))
	b.tick(t0.Add(time.Hour))
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeOverload}) {
		t.Errorf("outcomes = %v, want overload", got)
	}
}

// What the audit log proves and the watch never delivered. The author is named only when the event surely wrote.
func watchGapCases() []scenario {
	lost := func(row, author string, candidates ...string) []want {
		return []want{{row: row, outcome: model.OutcomeWatchGap, author: author, candidates: candidates}}
	}
	return []scenario{
		{name: "watch gap/RR policy off: a patch answered with an unseen version", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11))}, want: lost(row11, "", alice)},
		{name: "watch gap/RR policy off: a PUT with version answered with an unseen one", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11))}, want: lost(row11, alice)},
		{name: "watch gap/policy on, Meta: a patch no write is left for", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))}, want: lost(rowA, alice)},
		{name: "watch gap/policy on, Meta: a create with generateName",
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless(), pol(model.OldNone, objUID))},
			want:   lost(rowA, alice)},
		{name: "watch gap/policy on: a delete the watch never showed", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v10, objUID))}, want: lost(rowGone, alice)},
		{name: "watch gap/RR policy off: a delete the watch never showed, answered with the object", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v12))}, want: lost(rowGone, alice)},
		{name: "watch gap/RR policy off: a deletecollection item the watch never showed", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless(), items(v10))},
			want:   lost(rowGone, "", alice)},
		{name: "watch gap/RR policy off: a deletecollection item at a version nobody saw", listed: true,
			writes: []releases.Write{deleted(v10)},
			events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless(), items(v11))},
			want:   []want{{row: row11, outcome: model.OutcomeWatchGap}, {row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "watch gap/RR policy off: a PUT that changed nothing found a version nobody saw", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v11), resp(objUID, v11))}, want: lost(row11, "")},
		{name: "watch gap/policy on, Meta: a create of an object the list showed is none", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, objUID))}},
		{name: "watch gap/policy on, Meta: the unseen version is the one a lost write made, told once", listed: true,
			writes: []releases.Write{modified(v11, v12, bumped(""))},
			events: []model.Event{
				ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(beforeSkew))},
			want: []want{{row: rowA, outcome: model.OutcomeWatchGap, author: alice},
				{row: row12, outcome: model.OutcomeApproximate, candidates: []string{bob}}}},
		{name: "watch gap/policy on: a replaced version nobody saw makes no other claim exact", listed: true,
			writes: []releases.Write{modified(v10, v12, bumped(""))},
			events: []model.Event{
				ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(beforeSkew))},
			want: []want{{row: rowA, outcome: model.OutcomeWatchGap, author: alice},
				{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "watch gap/policy on: a write follows a version nobody saw", listed: true,
			writes: []releases.Write{modified(v11, v12, bumped(""))},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v11, objUID))},
			want: []want{{row: row11, outcome: model.OutcomeWatchGap},
				{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
	}
}
