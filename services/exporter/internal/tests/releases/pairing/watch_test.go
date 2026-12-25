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
	other    = "watch-1"
	wantNone = "gaps = %v, want none"
)

func (b *bench) list(name, reason string, since, when time.Time, last bool, objects ...releases.Object) {
	b.recordOf(name, &releases.Record{Kind: releases.KindOpen, At: when, Since: since, Reason: reason, Last: last, Objects: objects}, true)
}

func (b *bench) otherProgress(at time.Time) {
	b.recordOf(other, &releases.Record{Kind: releases.KindProgress, At: at,
		Through: []releases.StreamPos{{Resource: b.resource, Namespace: namespace, Through: at}}}, true)
}

func (b *bench) otherWrite(w releases.Write, at time.Time) {
	b.recordOf(other, &releases.Record{Kind: releases.KindWrite, At: at, Write: &w}, true)
}

func gapsOf(b *bench) []string {
	return slices.DeleteFunc(collect(b.out).told, func(outcome string) bool { return !isGap(outcome) })
}

// started is a bench two producers watch.
func started(objects ...releases.Object) *bench {
	b := newBench(pairing.Defaults(true), configMap, objects...)
	b.list(other, releases.OpenStart, time.Time{}, t0, true, objects...)
	b.beat(base)
	return b
}

// Without a producer to say what the watch saw, a write only the audit log shows stays pending.
func TestStoppedWatchIsNoGapUntilItIsBack(t *testing.T) {
	for _, jump := range []time.Duration{time.Hour, day} {
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.move(base)
		b.feed(ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11)))
		back := t0.Add(jump)
		for _, now := range []time.Time{back, back.Add(jump)} {
			b.beat(now)
			b.tick(now)
		}
		if got := collect(b.out); len(got.told) != none || len(got.gaps) != none {
			t.Fatalf("while the watch is stopped: outcomes = %v, gaps = %v, want none", got.told, got.gaps)
		}
		back = back.Add(jump)
		b.list(other, releases.OpenStart, time.Time{}, back, true, releases.Object{Name: objName, UID: objUID, Version: v12})
		b.otherProgress(back.Add(two * time.Minute))
		b.tick(back.Add(two * time.Minute))
		got := collect(b.out)
		matches(t, got.verdicts[row11], want{row: row11, outcome: model.OutcomeWatchGap, author: alice, note: model.NoteUnwatched})
		if len(got.gaps) != two || got.gaps[none].Kind != model.GapRestart || got.gaps[one].Kind != model.GapObject {
			t.Errorf("gaps = %+v, want the restart and the object", got.gaps)
		}
	}
}

// The new producer's list is not compared before the old one's records, still on their way, had their chance.
func TestNewListWaitsForALateProducer(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.move(base)
	opened := base.Add(two * time.Minute)
	b.list(other, releases.OpenRelist, base, opened, true, releases.Object{Name: objName, UID: objUID, Version: v11})
	now := t0.Add(time.Hour)
	b.beat(now)
	b.tick(now)
	b.write(modified(v10, v11), base.Add(time.Second))
	b.progress(opened.Add(two * time.Minute))
	b.tick(now)
	if got := collect(b.out).gaps; len(got) != none {
		t.Errorf("gaps = %+v, want none", got)
	}
}

func TestWriteBeforeALateOneIsNoGap(t *testing.T) {
	b := started(listedObject())
	b.otherWrite(modified(v11, v12), base.Add(two*time.Second))
	now := t0.Add(time.Hour)
	b.beat(now)
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(secondWrite)))
	b.tick(now)
	b.write(modified(v10, v11), base.Add(time.Second))
	b.tick(now)
	for ; now.Before(t0.Add(3 * time.Hour)); now = now.Add(time.Minute) {
		b.move(now)
		b.otherProgress(now)
		b.tick(now)
	}
	if got := gapsOf(b); len(got) != none {
		t.Errorf(wantNone, got)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
}

// A request that changed nothing may end long after the writes around it: they are held until the watch passed its end.
func TestSlowRequestOutlivesTheWritesAroundIt(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	slow := ev(eventB, bob, model.VerbPatch, resp(objUID, v11), at(beforeSkew))
	slow.Stage = base.Add(30 * time.Second)
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), slow, ev(eventC, carol, model.VerbPatch, pol(v11, objUID), at(secondWrite)))
	b.move(base)
	now := t0.Add(time.Hour)
	b.beat(now)
	b.tick(now)
	b.deliver([]releases.Write{modified(v10, v11), modified(v11, v12)}, func() { b.tick(now) })
	afterWrites := pairing.DefaultLag + (two+one)*time.Second
	for _, through := range []time.Duration{afterWrites, two * pairing.DefaultLag} {
		now = now.Add(two * pairing.DefaultKeep)
		b.beat(now)
		b.progress(base.Add(through))
		b.tick(now)
	}
	if got := gapsOf(b); len(got) != none {
		t.Errorf(wantNone, got)
	}
}

// A producer whose clock is ahead must not make the other one look stopped.
func TestProducerClockAheadHidesNoLateWrite(t *testing.T) {
	b := started(listedObject())
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	b.otherProgress(t0.Add(day))
	b.tick(base.Add(two * time.Minute))
	b.tick(base.Add(two * time.Minute))
	if got := gapsOf(b); len(got) != none {
		t.Errorf("gaps = %v, want none while the other producer is late", got)
	}
}

func TestEndedProducerDoesNotSpeakForAStoppedOne(t *testing.T) {
	b := started(listedObject())
	b.record(&releases.Record{Kind: releases.KindClose, At: t0.Add(time.Second)}, true)
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	now := t0.Add(time.Hour)
	b.record(&releases.Record{Kind: releases.KindProgress, At: now}, true)
	b.beat(now)
	b.tick(now)
	if got := gapsOf(b); len(got) != none {
		t.Errorf(wantNone, got)
	}
}

// An event the first write gave back for a better one is free for a write that comes later.
func TestEventGivenBackExplainsALateWrite(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.write(modified(v10, v11), base.Add(time.Second))
	for i, in := range []model.Event{ev(eventA, alice, model.VerbPatch), ev(eventB, bob, model.VerbPatch, at(beforeSkew))} {
		now := base.Add(time.Duration(i+7) * time.Minute)
		b.feed(in)
		b.beat(now)
		b.tick(now)
	}
	final := base.Add(time.Hour)
	b.beat(final)
	b.tick(final)
	b.write(modified(v11, v12), base.Add(two*time.Second))
	b.tick(final)
	matches(t, collect(b.out).verdicts[row12], want{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}})
}

func TestEventWaitsForTheFirstList(t *testing.T) {
	b := &bench{engine: pairing.New(pairing.Defaults(true), t0), resource: configMap, seqs: map[string]uint64{}}
	b.beat(base)
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	now := t0.Add(time.Hour)
	b.beat(now)
	b.tick(now)
	b.list(producer, releases.OpenStart, time.Time{}, t0, true, listedObject())
	b.write(modified(v10, v11), base.Add(time.Second))
	b.tick(now)
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
}

// A write a slow producer delivers in the end takes back the gap told for its event.
func TestWatchGapIsWithdrawnByTheLateWrite(t *testing.T) {
	b := started(listedObject())
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	now := base.Add(12 * time.Minute)
	b.move(now)
	b.tick(now)
	if got := outcomes(b, rowA); !slices.Equal(got, []string{model.OutcomeWatchGap}) {
		t.Fatalf("while one producer is far behind: outcomes = %v, want a watch gap", got)
	}
	b.otherWrite(modified(v10, v11), base.Add(time.Second))
	b.tick(now)
	if got := outcomes(b, rowA); !slices.Equal(got, []string{model.OutcomeWatchGap, model.OutcomeWithdrawn}) {
		t.Errorf("once it delivered the write: outcomes = %v, want the gap withdrawn", got)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
}

// While a list with the version is still coming in, nothing says yet that a gap told before was none.
func TestWatchGapStaysWhileAListComesIn(t *testing.T) {
	b := started(listedObject())
	b.feed(ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11)))
	now := base.Add(12 * time.Minute)
	b.move(now)
	b.tick(now)
	b.list(other, releases.OpenRelist, base, now, false, object(objUID, v11))
	b.feed(ev(eventB, bob, model.VerbPatch, at(12*perMinute)))
	b.tick(now)
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeWatchGap}) {
		t.Errorf("outcomes = %v, want one watch gap", got)
	}
}

func TestDeletionGapIsTakenBackOnlyByTheDeletion(t *testing.T) {
	const first, last = 20, 100
	for _, delivered := range []bool{false, true} {
		b := started(listedObject())
		b.feed(ev(eventA, alice, model.VerbDelete, pol(v10, objUID)))
		now := base.Add(12 * time.Minute)
		b.move(now)
		b.tick(now)
		expected := []string{model.OutcomeWatchGap}
		if delivered {
			b.otherWrite(deleted(v10), base.Add(time.Second))
			b.tick(now)
			expected = append(expected, model.OutcomeWithdrawn)
			matches(t, collect(b.out).verdicts[row12], want{row: row12, outcome: model.OutcomeProven, author: alice})
		}
		// A new object of that name keeps the group in use long after the delete's event was let go of.
		for i := first; i < last; i++ {
			now = base.Add(time.Duration(i) * time.Minute)
			w := modified(strconv.Itoa(i-1), strconv.Itoa(i))
			if i == first {
				w = recreated()
			}
			w.UID = newUID
			b.write(w, now)
			b.move(now)
			b.tick(now)
		}
		if got := outcomes(b, rowGone); !slices.Equal(got, expected) {
			t.Errorf("delivered late = %t: outcomes = %v, want %v", delivered, got, expected)
		}
	}
}

// A finalizer keeps the object: the write that starts its deletion explains the request as well.
func TestDeletionGapIsTakenBackByTheStart(t *testing.T) {
	b := started(listedObject())
	b.feed(ev(eventA, alice, model.VerbDelete, pol(v10, objUID)))
	now := base.Add(12 * time.Minute)
	b.move(now)
	b.tick(now)
	start := modified(v10, v11)
	start.DeleteStart, start.DeletedAt = true, base
	b.otherWrite(start, base.Add(time.Second))
	b.tick(now)
	if got := outcomes(b, rowGone); !slices.Equal(got, []string{model.OutcomeWatchGap, model.OutcomeWithdrawn}) {
		t.Errorf("outcomes = %v, want the gap withdrawn", got)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
}

// Records refused for lack of room say nothing of a deletion told before, also when they are of its time.
func TestDeletionGapStaysThroughAnOverload(t *testing.T) {
	opts := pairing.Defaults(true)
	opts.MaxKeys = one
	b := newBench(opts, configMap, listedObject())
	b.list(other, releases.OpenStart, time.Time{}, t0, true, listedObject())
	b.feed(ev(eventA, alice, model.VerbDelete, pol(v10, objUID)))
	now := base.Add(12 * time.Minute)
	b.move(now)
	b.tick(now)
	for i, at := range []time.Duration{-time.Second, time.Minute} {
		b.otherWrite(releases.Write{Name: elsewhere, UID: newUID, Version: strconv.Itoa(i + two), Event: releases.EventModified}, base.Add(at))
	}
	now = now.Add(12 * time.Minute)
	b.move(now)
	b.tick(now)
	if got := outcomes(b, rowGone); !slices.Equal(got, []string{model.OutcomeWatchGap}) {
		t.Errorf("outcomes = %v, want one watch gap", got)
	}
}

// The producer that missed a write names an older version before the next one.
func TestProducersDisagreeOnThePreviousVersion(t *testing.T) {
	byAlice := ev(eventA, alice, model.VerbPatch, pol(v10, objUID))
	byBob := ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(secondWrite))
	byCarol := ev(eventC, carol, model.VerbPatch, pol(v12, objUID), at(thirdWrite))
	proven := want{outcome: model.OutcomeProven, author: carol}
	for name, c := range map[string]struct {
		first, second string
		want          want
	}{
		"the first missed one":              {v11, v12, proven},
		"the second missed one":             {v12, v11, proven},
		"the second missed two":             {v12, v10, proven},
		"the first saw none before":         {"", v12, proven},
		"the second saw none before":        {v12, "", proven},
		"no version follows from the other": {v12, v9, want{outcome: model.OutcomeApproximate, candidates: []string{carol}}},
	} {
		t.Run(name, func(t *testing.T) {
			b := started(listedObject())
			b.write(modified(v10, v11), base.Add(time.Second))
			b.write(modified(v11, v12), base.Add(two*time.Second))
			b.write(modified(c.first, v13), base.Add((two+one)*time.Second))
			b.otherWrite(modified(c.second, v13), base.Add((two+one)*time.Second))
			b.feed(byAlice, byBob, byCarol)
			now := base.Add(12 * time.Minute)
			b.move(now)
			b.otherProgress(now)
			b.tick(now)
			c.want.row = objUID + "@13"
			got := collect(b.out).verdicts
			matches(t, got[c.want.row], c.want)
			matches(t, got[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
			matches(t, got[row12], want{row: row12, outcome: model.OutcomeProven, author: bob})
		})
	}
}

// A create is a gap only where the watch should have shown it, and no list did.
func TestCreateWithoutAWrite(t *testing.T) {
	create := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless(), pol(model.OldNone, objUID))
	before := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless(), pol(model.OldNone, objUID), at(-2*perMinute))
	answered := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), resp(objUID, v11))
	listed := releases.Object{Name: objName, UID: objUID, Version: v11}
	for name, c := range map[string]struct {
		event model.Event
		then  func(b *bench)
		ended bool
		gaps  int
	}{
		"watched":               {event: create, then: func(*bench) {}, gaps: one},
		"before the first list": {event: before, then: func(*bench) {}},
		"after the watch ended": {event: create, ended: true, then: func(b *bench) {
			b.record(&releases.Record{Kind: releases.KindClose, At: t0}, true)
		}},
		"listed again": {event: create, then: func(b *bench) {
			b.list(producer, releases.OpenRelist, base, base.Add(time.Minute), true, listed)
		}, gaps: one},
		"in a list still coming in": {event: create, then: func(b *bench) {
			b.list(other, releases.OpenRelist, base, base.Add(time.Minute), false, listed)
		}},
		"named, in a list still coming in": {event: answered, then: func(b *bench) {
			b.list(other, releases.OpenRelist, base, base.Add(time.Minute), false, listed)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(pairing.Defaults(true), configMap)
			b.beat(base)
			b.feed(c.event)
			c.then(b)
			for now := base; now.Before(base.Add(time.Hour)); now = now.Add(time.Minute) {
				b.beat(now)
				if !c.ended {
					b.progress(now)
				}
				b.tick(now)
			}
			if got := gapsOf(b); len(got) != c.gaps {
				t.Errorf("gaps = %v, want %d", got, c.gaps)
			}
		})
	}
}
