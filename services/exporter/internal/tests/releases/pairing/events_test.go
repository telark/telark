package pairing_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const pods = "pods"

// An event that comes after the verdict amends it while the write is held; one far too late is refused, for a replay.
func TestLateEventAmendsTheVerdict(t *testing.T) {
	for input, cause := range map[string]string{model.InputWebhook: model.CauseLate, model.InputFile: model.CauseFile} {
		t.Run(input, func(t *testing.T) {
			b := newBench(pairing.Defaults(true), configMap, listedObject())
			b.beat(base)
			b.write(modified(v10, v11), base.Add(time.Second))
			told := base.Add(7 * time.Minute)
			b.move(told)
			b.tick(told)
			if got := outcomes(b, row11); len(got) != one || got[0] != model.OutcomeAuditGap {
				t.Fatalf("before the event: outcomes = %v, want an audit gap", got)
			}
			b.out = nil
			late := ev(eventA, alice, model.VerbPatch, pol(v10, objUID))
			late.Resource, late.Input = configMap, input
			if !b.engine.Event(&late, true) {
				t.Fatal("the late event was refused")
			}
			b.tick(told)
			if len(b.out) != one || b.out[0].Type != model.EntryAmend || b.out[0].Verdict.Cause != cause {
				t.Fatalf("entries = %+v, want one amend because of a %s", b.out, cause)
			}
			matches(t, *b.out[0].Verdict, want{row: row11, outcome: model.OutcomeProven, author: alice})

			final := base.Add(time.Hour)
			b.move(final)
			b.tick(final)
			if b.engine.Event(&late, true) {
				t.Error("an event for writes no longer held was taken")
			}
		})
	}
}

// The table's rows for Pods: evictions, bindings and exec sessions all name a resource nobody watches.
func TestScope(t *testing.T) {
	pod := ev(eventA, alice, model.VerbDelete)
	pod.Resource = pods
	watched, excluded, grouped := ev(eventA, alice, model.VerbDelete), ev(eventA, alice, model.VerbDelete), ev(eventA, alice, model.VerbDelete)
	excluded.Namespace, grouped.Group = "kube-system", "example.com"
	engine := pairing.New(pairing.Defaults(true), t0)
	if engine.InScope(&watched) {
		t.Error("an event is in scope before discovery said what it watches")
	}
	engine.Record(&releases.Record{Kind: releases.KindScope, Producer: producer, Seq: one, At: t0,
		Scope: &releases.Scope{Resources: []string{configMap}, Excluded: []string{excluded.Namespace}}}, one)
	for name, c := range map[string]struct {
		event model.Event
		want  bool
	}{
		"watched": {watched, true}, "a Pod": {pod, false}, "an excluded namespace": {excluded, false}, "another group": {grouped, false},
	} {
		if got := engine.InScope(&c.event); got != c.want {
			t.Errorf("%s: in scope = %t, want %t", name, got, c.want)
		}
	}
}

// None of these requests writes an object. Were one handed to the engine all the same, even with its resource watched, it proves no write.
func TestAccessEventIsNoWatchGap(t *testing.T) {
	for _, subresource := range []string{model.SubExec, model.SubAttach} {
		for _, verb := range []string{model.VerbCreate, "get"} {
			c := scenario{resource: pods, listed: true,
				events: []model.Event{ev(eventA, alice, verb, code(http.StatusSwitchingProtocols), sub(subresource))}}
			check(t, run(c), c)
		}
	}
	for name, c := range map[string]scenario{
		"port-forward": {resource: pods, listed: true, events: []model.Event{
			ev(eventA, alice, model.VerbCreate, code(http.StatusSwitchingProtocols), sub("portforward")),
			ev(eventB, alice, "get", code(http.StatusSwitchingProtocols), sub("portforward"))}},
		"token request": {resource: "serviceaccounts", listed: true, events: []model.Event{
			ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), sub("token")),
			ev(eventB, alice, model.VerbCreate, code(http.StatusCreated), sub("token"), pol(model.OldNone, ""))}},
	} {
		t.Run(name, func(t *testing.T) { check(t, run(c), c) })
	}
}

// Most events of a cluster are of what discovery does not watch. They take no room, or they would push out those a write needs.
func TestForeignEventsTakeNoRoom(t *testing.T) {
	const crowd = 20
	opts := pairing.Defaults(true)
	opts.MaxKeys = crowd
	b := newBench(opts, configMap, listedObject())
	for i := range crowd {
		b.beat(base.Add(-time.Duration(i) * time.Second))
	}
	b.beat(base)
	b.write(modified(v10, v11), base.Add(time.Second))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	b.goOn(base.Add(time.Minute), base.Add(time.Hour))
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
	if got := b.engine.Unmatched(); got != none {
		t.Errorf("unmatched = %d, want none of the foreign ones", got)
	}
}

// The scope is told apart from the events: one that came before it, or after its namespace was just left out, still has a write.
func TestEventAroundAChangeOfScope(t *testing.T) {
	scope := func(excluded ...string) *releases.Record {
		return &releases.Record{Kind: releases.KindScope, At: t0, Scope: &releases.Scope{Resources: []string{configMap}, Excluded: excluded}}
	}
	for _, before := range []bool{false, true} {
		b := &bench{engine: pairing.New(pairing.Defaults(true), t0), resource: configMap, seqs: map[string]uint64{}}
		request := ev(eventA, alice, model.VerbPatch, pol(v10, objUID))
		if before {
			b.feed(request)
		}
		b.record(scope(), true)
		b.list(producer, releases.OpenStart, time.Time{}, t0, true, listedObject())
		b.beat(base)
		b.write(modified(v10, v11), base.Add(time.Second))
		if !before {
			b.record(scope(namespace), true)
			b.feed(request)
		}
		b.goOn(base.Add(time.Minute), base.Add(time.Hour))
		if got := collect(b.out).verdicts[row11]; got.Outcome != model.OutcomeProven || got.Author != alice {
			t.Errorf("before the scope = %t: %s by %q, want proven by alice", before, got.Outcome, got.Author)
		}
	}
}

// The audit event of the first write of a namespace taken in again may come before the scope that says so, and wait over restarts.
func TestEventBeforeItsNamespaceIsTakenIn(t *testing.T) {
	start := func() *bench {
		b := &bench{engine: pairing.New(pairing.Defaults(true), t0), resource: configMap, seqs: map[string]uint64{}}
		b.scope(namespace)
		b.beat(t0)
		b.tick(t0)
		b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
		return b
	}
	takenIn := func(t *testing.T, b *bench, restart func()) {
		b.scope()
		b.list(producer, releases.OpenStart, time.Time{}, t0, true, listedObject())
		b.beat(base)
		b.write(modified(v10, v11), base.Add(time.Second))
		restart()
		b.goOn(base.Add(time.Minute), base.Add(time.Hour))
		if got := collect(b.out).verdicts[row11]; got.Outcome != model.OutcomeProven || got.Author != alice {
			t.Errorf("%s by %q, want proven by alice", got.Outcome, got.Author)
		}
	}
	takenIn(t, start(), func() {})
	eachRestart(t, func(t *testing.T, indexed, torn bool) {
		b := start()
		b.again(t0, indexed, torn)
		takenIn(t, b, func() {
			b.again(base.Add(two*time.Second), indexed, torn)
			b.again(base.Add(two*time.Second), indexed, torn)
		})
	})
}

// The scope that takes the namespace in was stored right before the exporter stopped. The next start has to know the event as well.
func TestEventTakenInWhileLoadingIsKept(t *testing.T) {
	b := &bench{engine: pairing.New(pairing.Defaults(true), t0), resource: configMap, seqs: map[string]uint64{}}
	b.scope(namespace)
	b.beat(t0)
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	b.disk.restarts = restarts{ticks: []int{two, four}, torn: true}
	b.tick(t0)
	b.scope()
	b.list(producer, releases.OpenStart, time.Time{}, t0, true, listedObject())
	b.write(modified(v10, v11), base.Add(time.Second))
	for range three {
		b.beat(base)
		b.tick(base)
	}
	b.goOn(base.Add(time.Minute), base.Add(time.Hour))
	if got := collect(b.out).verdicts[row11]; got.Outcome != model.OutcomeProven || got.Author != alice {
		t.Errorf("%s by %q, want proven by alice", got.Outcome, got.Author)
	}
}
