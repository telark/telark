package pairing_test

import (
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	// smallHeap is the garbage collector's target for the package, in percent.
	smallHeap = 25

	alice     = "alice"
	bob       = "bob"
	carol     = "carol"
	manager   = "kubectl"
	namespace = "shop"
	objName   = "cart"
	objUID    = "u1"
	newUID    = "u2"
	configMap = "configmaps"
	producer  = "watch-0"
	row11     = objUID + "@11"
	row12     = objUID + "@12"
	step      = 100 * time.Millisecond
)

const (
	none = 0
	one  = 1
	two  = 2
	four = 4

	afterV11, afterV12 = 11, 12
	busyUntil          = 100

	eventA = "a1"
	eventB = "b1"
	eventC = "c1"

	v8  = "8"
	v9  = "9"
	v10 = "10"
	v11 = "11"
	v12 = "12"
	v13 = "13"
	v14 = "14"
	v15 = "15"
	v16 = "16"
	v20 = "20"

	rowA    = "audit:" + eventA
	row20   = newUID + "@" + v20
	rowGone = objUID + "@deleted"

	// In steps of a scenario, whose writes are seen one second apart: a request between the first and the second write, or
	// the second and the third, one the first write may still have come from, and one it cannot.
	perMinute   = int(time.Minute / step)
	secondWrite = 12
	thirdWrite  = 23
	beforeSkew  = 5
	afterSkew   = 40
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
	row, outcome, author, via, requester, basis, note string
	candidates                                        []string
}

type result struct {
	verdicts map[string]model.Verdict
	gaps     []model.Gap
	counts   int
	// when is the time each gap was told.
	when map[model.Gap]time.Time
	// told is every outcome in the order it was written, also those amended later.
	told []string
}

type option func(*model.Event)

// pace is how the exporter ticks: next gives each step, late delivers the audit events only after the first one, and
// lateWatch the writes, each before a tick of its own, while the audit input is far ahead of them.
type pace struct {
	next      func() time.Duration
	late      bool
	lateWatch bool
	restarts  restarts
}

type bench struct {
	engine   *pairing.Engine
	resource string
	seqs     map[string]uint64
	out      []model.Entry
	when     map[model.Gap]time.Time
	disk     disk
	// watching are the producers that go on after the scenario, the first one if there are none.
	watching []string
}

// TestMain keeps the heap small. The race detector clears what it knows of all of it again and again, which takes most of the
// time of a run with -race and coverage once the heap has grown.
func TestMain(m *testing.M) {
	debug.SetGCPercent(smallHeap)
	m.Run()
}

func newBench(opts pairing.Options, resource string, objects ...releases.Object) *bench {
	b := &bench{engine: pairing.New(opts, t0), resource: resource, seqs: map[string]uint64{}}
	b.scope()
	b.record(&releases.Record{Kind: releases.KindOpen, At: t0, Reason: releases.OpenStart, Last: true, Objects: objects}, true)
	b.tick(t0)
	return b
}

// scope says what is watched: the resource, but not where the heartbeats come from.
func (b *bench) scope(excluded ...string) {
	scope := &releases.Scope{Resources: []string{b.resource}, Excluded: append([]string{elsewhere}, excluded...)}
	b.record(&releases.Record{Kind: releases.KindScope, At: t0, Scope: scope}, true)
}

func (b *bench) record(r *releases.Record, ledger bool) { b.recordOf(producer, r, ledger) }

func (b *bench) recordOf(name string, r *releases.Record, ledger bool) {
	b.seqs[name]++
	r.Producer, r.Seq, r.Resource, r.Namespace = name, b.seqs[name], b.resource, namespace
	b.take(input{record: r, stored: ledger && r.Kind != releases.KindProgress})
}

func (b *bench) write(w releases.Write, at time.Time) {
	b.record(&releases.Record{Kind: releases.KindWrite, At: at, Write: &w}, !w.StatusOnly)
}

func (b *bench) feed(events ...model.Event) {
	for i := range events {
		events[i].Resource = b.resource
		b.take(input{event: &events[i], stored: events[i].Subresource != model.SubStatus})
	}
}

// beat is an event elsewhere: it tells the engine how far its audit input has come.
func (b *bench) beat(at time.Time) {
	b.take(input{event: &model.Event{ID: "heartbeat " + at.String(), Input: model.InputWebhook, Verb: model.VerbPatch, Code: http.StatusOK, User: bob,
		Resource: b.resource, Namespace: elsewhere, Name: objName, Received: at, Stage: at}})
}

// progress is what a producer tells every 30 seconds: how far its watch has come.
func (b *bench) progress(at time.Time) {
	b.record(&releases.Record{Kind: releases.KindProgress, At: at,
		Through: []releases.StreamPos{{Resource: b.resource, Namespace: namespace, Through: at}}}, true)
}

// move brings both inputs up to a time.
func (b *bench) move(at time.Time) {
	b.beat(at)
	b.progress(at)
}

func (b *bench) tick(now time.Time) {
	out := b.engine.Tick(now)
	for _, entry := range out {
		if entry.Gap != nil && b.when != nil {
			b.when[*entry.Gap] = now
		}
	}
	b.out = append(b.out, out...)
	b.disk.save(b.engine, out)
	b.restart(now)
}

func everyMinute() time.Duration { return time.Minute }

func run(c scenario) result { return runAt(c, pace{next: everyMinute}) }

func runAt(c scenario, p pace) result { return collect(playAt(c, p).out) }

func playAt(c scenario, p pace) *bench {
	resource := c.resource
	if resource == "" {
		resource = configMap
	}
	var objects []releases.Object
	if c.listed {
		objects = []releases.Object{{Name: objName, UID: objUID, Version: v10, Terminating: c.terminating}}
	}
	b := newBench(pairing.Defaults(true), resource, objects...)
	b.disk.restarts = p.restarts
	b.beat(base)
	if c.eventsFirst && !p.late {
		b.feed(c.events...)
	}
	if !p.lateWatch {
		b.deliver(c.writes, func() {})
	}
	if !c.eventsFirst && !p.late {
		b.feed(c.events...)
	}
	now := t0.Add(p.next())
	if p.late {
		b.tick(now)
		b.feed(c.events...)
	}
	if p.lateWatch {
		b.beat(now)
		b.tick(now)
		b.deliver(c.writes, func() { b.tick(now) })
	}
	// The exporter ticks on until the hour of the writes is closed, with audit events of others still coming in.
	end := now.Add(hoursClosed.Sub(t0))
	for ; now.Before(end); now = now.Add(p.next()) {
		b.move(now)
		b.tick(now)
	}
	b.move(end)
	b.tick(end)
	b.rest(end)
	return b
}

func (b *bench) deliver(writes []releases.Write, then func()) {
	for i := range writes {
		b.write(writes[i], base.Add(time.Second*time.Duration(i+one)))
		then()
	}
}

func collect(out []model.Entry) result {
	r := result{verdicts: map[string]model.Verdict{}}
	for _, entry := range out {
		switch entry.Type {
		case model.EntryVerdict, model.EntryAmend:
			r.verdicts[shown(entry.Verdict.Row)] = *entry.Verdict
			r.told = append(r.told, entry.Verdict.Outcome)
		case model.EntryGap:
			r.gaps = append(r.gaps, *entry.Gap)
		case model.EntryCount:
			r.counts += entry.Count.Writes
		default:
		}
	}
	return r
}

// shown leaves out of the row of an audit event what tells it from another one with the same audit ID.
func shown(row string) string {
	if audit, _, ok := strings.Cut(row, "@"); ok && strings.HasPrefix(row, "audit:") {
		return audit
	}
	return row
}

func check(t *testing.T, got result, c scenario) {
	t.Helper()
	if len(got.gaps) > none {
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
	if v.Requester != w.requester {
		t.Errorf("row %s: requester = %q, want %q", w.row, v.Requester, w.requester)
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
		ID: id, Input: model.InputWebhook, Verb: verb, Code: http.StatusOK, User: user, Manager: manager,
		Resource: configMap, Namespace: namespace, Name: objName, Received: base, Stage: base.Add(2 * step),
	}
	for _, o := range opts {
		o(&in)
	}
	return in
}

func code(c int) option            { return func(in *model.Event) { in.Code = c } }
func nameless() option             { return func(in *model.Event) { in.Name = "" } }
func via(user string) option       { return func(in *model.Event) { in.Via = user } }
func sub(s string) option          { return func(in *model.Event) { in.Subresource = s } }
func same() option                 { return func(in *model.Event) { in.Policy.Same = true } }
func gone1() option                { return func(in *model.Event) { in.Gone = true } }
func fieldManager(m string) option { return func(in *model.Event) { in.Manager = m } }

// marked is an answer that shows the object on its way out: a finalizer still holds it, or the request removed the last one.
func marked() option { return func(in *model.Event) { in.DeletedAt = base } }

// client is a PUT of an object as it was read: the audit log takes both its UID and its version from the body.
func client(version string) option {
	return func(in *model.Event) { in.ObjectUID, in.ObjectVersion = objUID, version }
}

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

func items(version string) option {
	return func(in *model.Event) { in.Items = []model.Item{{Name: objName, UID: objUID, Version: version}} }
}

func bumped(subresource string) releases.Manager {
	return releases.Manager{Name: manager, Operation: "Update", Subresource: subresource, Time: base, Bumped: true}
}

// rescaled is what the first scale by a manager leaves: the API server writes that entry without a time.
func rescaled() releases.Manager {
	return releases.Manager{Name: manager, Operation: "Update", Subresource: model.SubScale, Bumped: true}
}

func modified(previous, version string, managers ...releases.Manager) releases.Write {
	return releases.Write{Name: objName, UID: objUID, Version: version, Previous: previous, Event: releases.EventModified, Managers: managers}
}

func created(uid, version string) releases.Write {
	return releases.Write{Name: objName, UID: uid, Version: version, Event: releases.EventAdded}
}

func deleted(previous string) releases.Write {
	return releases.Write{Name: objName, UID: objUID, Version: v12, Previous: previous, Event: releases.EventDeleted}
}

func recreated() releases.Write { return created(newUID, v20) }
