package pairing_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	container = "app"
	importer  = "ops-admin"
	otherName = "db"
)

func exec(id, user string, opts ...option) model.Event {
	in := ev(id, user, model.VerbCreate, code(http.StatusSwitchingProtocols), sub(model.SubExec))
	in.Resource, in.Container = pods, container
	for _, o := range opts {
		o(&in)
	}
	return in
}

func resource(name string) option { return func(in *model.Event) { in.Resource = name } }
func onOther() option             { return func(in *model.Event) { in.Name = otherName } }
func fromFile() option {
	return func(in *model.Event) { in.Input, in.Importer = model.InputFile, importer }
}

func later(start, end time.Duration) option {
	return func(in *model.Event) { in.Received, in.Stage = in.Received.Add(start), in.Stage.Add(end) }
}

func sessionOf(t *testing.T, in model.Event) *model.Access {
	t.Helper()
	writes, sessions := pairing.Split([]model.Event{in})
	if len(writes) != none || len(sessions) != one {
		t.Fatalf("split = %+v and %+v, want one session", writes, sessions)
	}
	return &sessions[none]
}

func reuses(entries []model.Entry) []string {
	var ids []string
	for _, entry := range entries {
		if entry.Gap != nil && entry.Gap.Kind == model.GapDuplicate {
			ids = append(ids, entry.Gap.Audit)
		}
	}
	return ids
}

func TestSplitKeepsSessionsFromTheEngine(t *testing.T) {
	write, pod := ev(eventA, alice, model.VerbPatch), ev(eventB, alice, model.VerbDelete, resource(pods))
	custom := exec(eventC, alice)
	custom.Group = "example.com"
	attach := exec("d1", bob, via(carol), sub(model.SubAttach), fromFile())
	writes, sessions := pairing.Split([]model.Event{write, exec("e1", alice), pod, attach, custom})
	if want := []model.Event{write, pod, custom}; !reflect.DeepEqual(writes, want) {
		t.Errorf("writes = %+v, want %+v", writes, want)
	}
	want := []model.Access{
		{ID: "e1", Input: model.InputWebhook, User: alice, Subresource: model.SubExec, Namespace: namespace, Pod: objName, Container: container,
			Start: base, End: base.Add(two * step)},
		{ID: "d1", Input: model.InputFile, Importer: importer, User: bob, Via: carol, Subresource: model.SubAttach, Namespace: namespace,
			Pod: objName, Container: container, Start: base, End: base.Add(two * step)},
	}
	if !slices.Equal(sessions, want) {
		t.Errorf("sessions = %+v, want %+v", sessions, want)
	}
}

func TestARepeatedSessionIsDropped(t *testing.T) {
	e := pairing.New(pairing.Defaults(true), t0)
	if !e.Session(sessionOf(t, exec(eventA, alice)), base) {
		t.Fatal("the first session was dropped")
	}
	for name, in := range map[string]model.Event{"webhook retry": exec(eventA, alice), "file import": exec(eventA, alice, fromFile())} {
		if e.Session(sessionOf(t, in), base) {
			t.Errorf("%s: the session was kept twice", name)
		}
	}
	if !e.Session(sessionOf(t, exec(eventB, alice)), base) {
		t.Error("a session with an audit ID of its own was dropped")
	}
	if got := reuses(e.Tick(base)); len(got) != none {
		t.Errorf("reused IDs = %v, want none", got)
	}
}

func TestAReusedIDKeepsEverySessionAndIsToldOnce(t *testing.T) {
	e := pairing.New(pairing.Defaults(true), t0)
	for name, in := range map[string]model.Event{
		"first": exec(eventA, alice), "user": exec(eventA, bob), "real user": exec(eventA, alice, via(bob)), "pod": exec(eventA, alice, onOther()),
		"subresource": exec(eventA, alice, sub(model.SubAttach)), "time": exec(eventA, alice, at(one)),
		"container": exec(eventA, alice, func(in *model.Event) { in.Container = "" }),
	} {
		if !e.Session(sessionOf(t, in), base) {
			t.Errorf("another %s: the session was dropped", name)
		}
	}
	if got := reuses(e.Tick(base)); !slices.Equal(got, []string{eventA}) {
		t.Errorf("reused IDs = %v, want %s once", got, eventA)
	}
}

// loaded is the engine after a restart, with or without an index of all but the last entry.
func loaded(ledger []model.Entry, indexed bool) *pairing.Engine {
	d := disk{}
	for _, entry := range ledger {
		d.append(entry)
	}
	stored := copied(d.ledger)
	last := uint64(len(stored))
	from := &pairing.Resume{Floor: last, Seq: last}
	var index *pairing.Index
	if indexed {
		folded := pairing.NewLoader(pairing.Options{}, time.Time{}, nil, from, pairing.Journal{})
		for i := range stored[:last-one] {
			folded.Load(&stored[i])
		}
		index = copied(folded.Index(last-one, ""))
		stored = stored[last-one:]
	}
	loader := pairing.NewLoader(pairing.Defaults(true), base, index, from, pairing.Journal{})
	for i := range stored {
		loader.Load(&stored[i])
	}
	return loader.Engine()
}

func TestSessionsOutliveARestart(t *testing.T) {
	first, second := sessionOf(t, exec(eventA, alice)), sessionOf(t, exec(eventA, bob))
	entry := func(in *model.Access) model.Entry { return model.Entry{Type: model.EntryAccess, At: base, Access: in} }
	told := model.Entry{Type: model.EntryGap, At: base, Gap: &model.Gap{Kind: model.GapDuplicate, Audit: eventA, Start: base, End: base}}
	for name, c := range map[string]struct {
		ledger  []model.Entry
		indexed bool
		reused  []string
	}{
		"whole ledger":                    {[]model.Entry{entry(first), entry(second), told}, false, nil},
		"with an index":                   {[]model.Entry{entry(first), entry(second), told}, true, nil},
		"stopped before the ID was told":  {[]model.Entry{entry(first), entry(second)}, false, []string{eventA}},
		"stopped, with the first indexed": {[]model.Entry{entry(first), entry(second)}, true, []string{eventA}},
	} {
		t.Run(name, func(t *testing.T) {
			e := loaded(c.ledger, c.indexed)
			for _, in := range []*model.Access{first, second} {
				if e.Session(in, base) {
					t.Errorf("the session of %s was kept again", in.User)
				}
			}
			if got := reuses(e.Tick(base)); !slices.Equal(got, c.reused) {
				t.Errorf("reused IDs = %v, want %v", got, c.reused)
			}
		})
	}
}

func TestPrunedSessionsAreForgotten(t *testing.T) {
	old, young := sessionOf(t, exec(eventA, alice)), sessionOf(t, exec(eventB, alice))
	e := loaded([]model.Entry{
		{Type: model.EntryAccess, At: base, Access: old}, {Type: model.EntryAccess, At: base.Add(time.Hour), Access: young},
		{Type: model.EntryPrune, At: base.Add(time.Hour), Prune: &model.Prune{From: base, To: base.Add(time.Minute)}},
	}, false)
	if !e.Session(old, base) {
		t.Error("a session whose entry was pruned is still held")
	}
	if e.Session(young, base) {
		t.Error("a session whose entry is still there was forgotten")
	}
}

func scoped(resources ...string) *pairing.Engine {
	e := pairing.New(pairing.Defaults(true), t0)
	e.Record(&releases.Record{Kind: releases.KindScope, Producer: producer, Seq: one, At: t0, Scope: &releases.Scope{Resources: resources}}, one)
	return e
}

func TestEventsWithOneAuditID(t *testing.T) {
	first := ev(eventA, alice, model.VerbPatch)
	generated := func(name string) option {
		return func(in *model.Event) { in.Name, in.Generated = name, name != "" }
	}
	for name, c := range map[string]struct {
		first, second model.Event
		repeated      bool
	}{
		"webhook retry":       {first, first, true},
		"file import":         {first, ev(eventA, alice, model.VerbPatch, fromFile()), true},
		"name cut off":        {ev(eventA, alice, model.VerbCreate, generated("web-1")), ev(eventA, alice, model.VerbCreate, generated("")), true},
		"another user":        {first, ev(eventA, bob, model.VerbPatch), false},
		"another real user":   {first, ev(eventA, alice, model.VerbPatch, via(bob)), false},
		"another verb":        {first, ev(eventA, alice, model.VerbUpdate), false},
		"another object":      {first, ev(eventA, alice, model.VerbPatch, onOther()), false},
		"another subresource": {first, ev(eventA, alice, model.VerbPatch, sub(model.SubScale)), false},
		"another namespace":   {first, ev(eventA, alice, model.VerbPatch, func(in *model.Event) { in.Namespace = elsewhere }), false},
		"another start":       {first, ev(eventA, alice, model.VerbPatch, later(time.Microsecond, none)), false},
		"another end":         {first, ev(eventA, alice, model.VerbPatch, later(none, time.Microsecond)), false},
	} {
		t.Run(name, func(t *testing.T) {
			e := scoped(configMap)
			e.Event(&c.first, true)
			if got := e.Held(&c.second); got != c.repeated {
				t.Errorf("held = %t, want %t", got, c.repeated)
			}
			e.Event(&c.second, true)
			e.Event(&c.second, true)
			var want []string
			if !c.repeated {
				want = []string{eventA}
			}
			if got := reuses(e.Tick(base)); !slices.Equal(got, want) {
				t.Errorf("reused IDs = %v, want %v", got, want)
			}
		})
	}
}

func TestAnIDSharedByAWriteAndASessionIsTold(t *testing.T) {
	write, session := ev(eventA, alice, model.VerbPatch), sessionOf(t, exec(eventA, alice))
	for name, take := range map[string]func(e *pairing.Engine){
		"write first":   func(e *pairing.Engine) { e.Event(&write, true); e.Session(session, base) },
		"session first": func(e *pairing.Engine) { e.Session(session, base); e.Event(&write, true) },
	} {
		e := scoped(configMap)
		take(e)
		if got := reuses(e.Tick(base)); !slices.Equal(got, []string{eventA}) {
			t.Errorf("%s: reused IDs = %v, want %s", name, got, eventA)
		}
	}
}

func TestAReusedIDNobodyStoresIsNotTold(t *testing.T) {
	e := scoped("secrets")
	for _, user := range []string{alice, bob} {
		in := ev(eventA, user, model.VerbPatch)
		e.Event(&in, false)
	}
	if got := reuses(e.Tick(base)); len(got) != none {
		t.Errorf("reused IDs = %v, want none", got)
	}
}

// Two writes nobody saw, made with one audit ID: neither gap may take the other's row, also not after a restart.
func TestAReusedIDHidesNoWatchGap(t *testing.T) {
	c := scenario{listed: true, events: []model.Event{
		ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventA, bob, model.VerbCreate, pol(model.OldNone, newUID), onOther()),
	}}
	ticks := []int{two, secondWrite, thirdWrite}
	for name, p := range map[string]pace{
		"no restart": {next: everyMinute},
		"restarted":  {next: everyMinute, restarts: restarts{ticks: ticks}},
		"torn":       {next: everyMinute, restarts: restarts{ticks: ticks, torn: true}},
		"indexed":    {next: everyMinute, restarts: restarts{ticks: ticks, indexed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			b := playAt(c, p)
			rows := map[string]string{}
			told := none
			for _, entry := range b.out {
				if entry.Verdict != nil && entry.Verdict.Outcome == model.OutcomeWatchGap {
					rows[entry.Verdict.Row] = entry.Verdict.Author
					told++
				}
			}
			authors := make([]string, none, len(rows))
			for _, author := range rows {
				authors = append(authors, author)
			}
			slices.Sort(authors)
			if told != two || !slices.Equal(authors, []string{alice, bob}) {
				t.Errorf("%d watch gaps in the rows %v, want one of each user", told, rows)
			}
			if got := reuses(b.out); !slices.Equal(got, []string{eventA}) {
				t.Errorf("reused IDs = %v, want %s once", got, eventA)
			}
		})
	}
}

func TestALateEventWithAReusedID(t *testing.T) {
	stored := ev(eventA, alice, model.VerbPatch, onOther(), pol(v10, objUID))
	told := model.Entry{Type: model.EntryGap, Gap: &model.Gap{Kind: model.GapDuplicate, Audit: eventA}}
	for name, c := range map[string]struct {
		late   model.Event
		ledger []model.Entry
		want   []string
	}{
		"another event":            {ev(eventA, bob, model.VerbPatch, fromFile()), nil, []string{eventA}},
		"another event, told":      {ev(eventA, bob, model.VerbPatch, fromFile()), []model.Entry{told}, nil},
		"the same event":           {ev(eventA, alice, model.VerbPatch, onOther(), pol(v10, objUID), fromFile()), nil, nil},
		"an audit ID of its own":   {ev(eventB, bob, model.VerbPatch, fromFile()), nil, nil},
		"the ID of an old session": {ev(eventC, bob, model.VerbPatch, fromFile()), nil, []string{eventC}},
	} {
		t.Run(name, func(t *testing.T) {
			now := base.Add(time.Hour)
			late := []*model.Event{&c.late}
			loader := pairing.NewReplay(pairing.Defaults(true), now, pairing.Journal{}, late)
			entries := append([]model.Entry{
				{Type: model.EntryAudit, Event: &stored}, {Type: model.EntryAccess, Access: sessionOf(t, exec(eventC, alice))},
			}, c.ledger...)
			for i := range entries {
				entries[i].Seq = uint64(i + one)
				loader.Load(&entries[i])
			}
			if got := reuses(loader.Amend(late, now)); !slices.Equal(got, c.want) {
				t.Errorf("reused IDs = %v, want %v", got, c.want)
			}
		})
	}
}

func TestANamespaceIsExcludedOnceDiscoverySaidSo(t *testing.T) {
	const hidden = "hidden"
	e := pairing.New(pairing.Defaults(true), base)
	if e.Excluded(hidden) {
		t.Error("a namespace is excluded before discovery said which ones are")
	}
	e.Record(&releases.Record{Producer: "watch", Seq: one, Kind: releases.KindScope, At: base,
		Scope: &releases.Scope{Excluded: []string{hidden}}}, one)
	if !e.Excluded(hidden) || e.Excluded("shown") {
		t.Errorf("excluded: hidden %t, shown %t, want only hidden", e.Excluded(hidden), e.Excluded("shown"))
	}
}
