package pairing_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	alice     = "alice"
	bob       = "bob"
	manager   = "kubectl"
	namespace = "shop"
	objName   = "cart"
	objUID    = "u1"
	newUID    = "u2"
	configMap = "configmaps"
	producer  = "watch-0"
	row11     = objUID + "@11"
	row12     = objUID + "@12"
	one       = 1
	step      = 100 * time.Millisecond
)

var (
	t0   = time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	base = t0.Add(time.Minute)
	// Base-4 digits, one bit per digit seen at each position: 10 is 22, 8 is 20.
	digitsOf10     = []byte{1 << 2, 1 << 2}
	digitsOf8And10 = []byte{1<<0 | 1<<2, 1 << 2}
	hoursClosed    = t0.Add(3 * time.Hour)
)

type scenario struct {
	name     string
	skip     string
	resource string
	// listed puts the object at version 10 in the first list.
	listed      bool
	terminating bool
	eventsFirst bool
	writes      []releases.Write
	events      []model.Event
	want        []want
	counts      int
}

type want struct {
	row, outcome, author, via, basis, note string
	candidates                             []string
}

type result struct {
	verdicts map[string]model.Verdict
	gaps     []model.Gap
	counts   int
}

type option func(*model.Event)

func run(c scenario) result {
	resource := c.resource
	if resource == "" {
		resource = configMap
	}
	e := pairing.New(pairing.Defaults(true), t0)
	var seq uint64
	record := func(r *releases.Record, ledger bool) {
		seq++
		r.Producer, r.Seq, r.Resource, r.Namespace = producer, seq, resource, namespace
		if ledger {
			e.Record(r, seq)
			return
		}
		e.Record(r, 0)
	}
	record(&releases.Record{Kind: releases.KindScope, At: t0, Scope: &releases.Scope{Resources: []string{resource}}}, true)
	opened := &releases.Record{Kind: releases.KindOpen, At: t0, Reason: releases.OpenStart, Last: true}
	if c.listed {
		opened.Objects = []releases.Object{{Name: objName, UID: objUID, Version: "10", Terminating: c.terminating}}
	}
	record(opened, true)
	e.Tick(t0)
	// An event elsewhere tells the engine its audit input works.
	e.Event(&model.Event{ID: "heartbeat", Input: model.InputWebhook, Verb: model.VerbPatch, Code: 200, User: bob,
		Resource: resource, Namespace: "elsewhere", Name: objName, Received: base, Stage: base}, true)
	feed := func() {
		for i := range c.events {
			c.events[i].Resource = resource
			e.Event(&c.events[i], true)
		}
	}
	if c.eventsFirst {
		feed()
	}
	for i := range c.writes {
		w := c.writes[i]
		at := base.Add(time.Second * time.Duration(i+one))
		record(&releases.Record{Kind: releases.KindWrite, At: at, Write: &w}, !w.StatusOnly)
	}
	if !c.eventsFirst {
		feed()
	}
	// The exporter ticks often: each write is judged soon after the watch and audit deadlines pass.
	var out []model.Entry
	for now := t0; !now.After(hoursClosed); now = now.Add(time.Minute) {
		out = append(out, e.Tick(now)...)
	}
	return collect(out)
}

func collect(out []model.Entry) result {
	r := result{verdicts: map[string]model.Verdict{}}
	for _, entry := range out {
		switch entry.Type {
		case model.EntryVerdict, model.EntryAmend:
			r.verdicts[entry.Verdict.Row] = *entry.Verdict
		case model.EntryGap:
			r.gaps = append(r.gaps, *entry.Gap)
		case model.EntryCount:
			r.counts += entry.Count.Writes
		}
	}
	return r
}

func check(t *testing.T, got result, c scenario) {
	t.Helper()
	if len(got.gaps) > 0 {
		t.Errorf("unexpected stream gaps: %+v", got.gaps)
	}
	if got.counts != c.counts {
		t.Errorf("counted writes = %d, want %d", got.counts, c.counts)
	}
	if len(got.verdicts) != len(c.want) {
		t.Errorf("verdict rows = %v, want %d", slices.Sorted(maps.Keys(got.verdicts)), len(c.want))
	}
	for _, w := range c.want {
		v, ok := got.verdicts[w.row]
		if !ok {
			t.Errorf("no verdict for row %s", w.row)
			continue
		}
		matches(t, v, w)
	}
}

func matches(t *testing.T, v model.Verdict, w want) {
	t.Helper()
	if v.Outcome != w.outcome || v.Author != w.author || v.Via != w.via {
		t.Errorf("row %s: outcome/author/via = %s/%q/%q, want %s/%q/%q", w.row, v.Outcome, v.Author, v.Via, w.outcome, w.author, w.via)
	}
	if w.basis != "" && v.Basis != w.basis {
		t.Errorf("row %s: basis = %s, want %s", w.row, v.Basis, w.basis)
	}
	if w.candidates != nil && !slices.Equal(v.Candidates, w.candidates) {
		t.Errorf("row %s: candidates = %v, want %v", w.row, v.Candidates, w.candidates)
	}
	if w.note != "" && !slices.Contains(v.Notes, w.note) {
		t.Errorf("row %s: notes = %v, want %s", w.row, v.Notes, w.note)
	}
}

func ev(id, user, verb string, opts ...option) model.Event {
	in := model.Event{
		ID: id, Input: model.InputWebhook, Verb: verb, Code: 200, User: user, Manager: manager,
		Resource: configMap, Namespace: namespace, Name: objName, Received: base, Stage: base.Add(2 * step),
	}
	for _, o := range opts {
		o(&in)
	}
	return in
}

func code(c int) option            { return func(in *model.Event) { in.Code = c } }
func named(name string) option     { return func(in *model.Event) { in.Name = name } }
func client(version string) option { return func(in *model.Event) { in.ObjectVersion = version } }
func via(user string) option       { return func(in *model.Event) { in.Via = user } }
func sub(s string) option          { return func(in *model.Event) { in.Subresource = s } }
func same() option                 { return func(in *model.Event) { in.Policy.Same = true } }
func gone1() option                { return func(in *model.Event) { in.Gone = true } }
func fieldManager(m string) option { return func(in *model.Event) { in.Manager = m } }

func at(steps int) option {
	return func(in *model.Event) {
		in.Received = base.Add(step * time.Duration(steps))
		in.Stage = in.Received.Add(2 * step)
	}
}

// resp is what a RequestResponse event read from the response body.
func resp(uid, version string) option {
	return func(in *model.Event) { in.UID, in.Version = uid, version }
}

func pol(old, uid string) option {
	return func(in *model.Event) { in.Policy = &model.Policy{Old: old, UID: uid} }
}

func digits(d ...byte) option {
	return func(in *model.Event) { in.Policy.Retried, in.Policy.Digits = true, d }
}

func items(uid, version string) option {
	return func(in *model.Event) { in.Items = []model.Item{{Name: objName, UID: uid, Version: version}} }
}

func bumped(name, subresource string) releases.Manager {
	return releases.Manager{Name: name, Operation: "Update", Subresource: subresource, Time: base, Bumped: true}
}

func modified(previous, version string, managers ...releases.Manager) releases.Write {
	return releases.Write{Name: objName, UID: objUID, Version: version, Previous: previous, Event: releases.EventModified, Managers: managers}
}

func created(uid, version string) releases.Write {
	return releases.Write{Name: objName, UID: uid, Version: version, Event: releases.EventAdded}
}

func deleted(previous, version string) releases.Write {
	return releases.Write{Name: objName, UID: objUID, Version: version, Previous: previous, Event: releases.EventDeleted}
}

func recreated() releases.Write { return created(newUID, "20") }
