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
