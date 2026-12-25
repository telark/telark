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

// goOn ticks every minute, with both inputs coming in.
func (b *bench) goOn(from, end time.Time) {
	for now := from; now.Before(end); now = now.Add(time.Minute) {
		b.move(now)
		b.tick(now)
	}
}

// bring gives late events to the engine, and those it refuses to a replay of the ledger, as the exporter does.
func (b *bench) bring(live bool, now time.Time, events ...model.Event) []model.Entry {
	var late []*model.Event
	for i := range events {
		events[i].Resource = b.resource
		if !b.engine.Event(&events[i], false) {
			late = append(late, &events[i])
		}
	}
	loader := pairing.NewReplay(pairing.Defaults(live), now, copied(b.disk.journal), late)
	for _, entry := range copied(b.disk.ledger) {
		loader.Load(&entry)
	}
	out := loader.Amend(late, now)
	for _, entry := range out {
		b.disk.append(entry)
	}
	b.out = append(b.out, out...)
	return out
}

func imported(in model.Event) model.Event {
	in.Input = model.InputFile
	return in
}

var lateBy = []int{9, 16, 40, 200}

// The verdict is stored and the exporter started again before the audit event of the write arrives.
func TestLateEventAfterARestartAmends(t *testing.T) {
	for _, minutes := range lateBy {
		for _, torn := range []bool{false, true} {
			b := newBench(pairing.Defaults(true), configMap, listedObject())
			b.beat(base)
			b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
			now := base.Add(time.Duration(minutes) * time.Minute)
			b.goOn(base, now)
			b.disk.restarts = restarts{ticks: []int{b.disk.ticks + one}, torn: torn}
			b.goOn(now, now.Add(time.Minute))
			now = now.Add(time.Minute)
			b.bring(true, now, ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
			b.again(now, false, torn)
			b.goOn(now, now.Add(time.Hour))
			if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeAuditGap, model.OutcomeProven}) {
				t.Errorf("after %d minutes, torn = %t: outcomes = %v, want the gap, then proven", minutes, torn, got)
			}
		}
	}
}

func importCases() []scenario {
	return slices.DeleteFunc(allCases(), func(c scenario) bool {
		// A status-only write goes into a count, and a write the watch never showed is told by the live input alone.
		return c.counts > none || !slices.ContainsFunc(c.want, func(w want) bool { return w.outcome == model.OutcomeProven }) ||
			slices.ContainsFunc(c.want, func(w want) bool { return isGap(w.outcome) })
	})
}

// The webhook lost every event of the case, and a file brings them in, a day later and more than once.
func TestImportOfWhatTheWebhookLost(t *testing.T) {
	for _, c := range importCases() {
		t.Run(c.name, func(t *testing.T) {
			lost := c
			lost.events = nil
			b := benchAfter(lost)
			end := t0.Add(day)
			files := slices.Clone(c.events)
			for i := range files {
				files[i] = imported(files[i])
			}
			b.bring(true, end, files...)
			got := collect(b.out)
			for _, w := range c.want {
				matches(t, got.verdicts[w.row], w)
				if v := got.verdicts[w.row]; v.Cause != model.CauseFile || !v.File || v.Event == nil {
					t.Errorf("row %s: cause = %q, file = %t, event = %v, want a file import with its event", w.row, v.Cause, v.File, v.Event)
				}
			}
			if again := b.bring(true, end, files...); len(again) != none {
				t.Errorf("the second import says %+v, want nothing", again)
			}
		})
	}
}

func benchAfter(c scenario) *bench {
	var objects []releases.Object
	if c.listed {
		objects = []releases.Object{{Name: objName, UID: objUID, Version: v10, Terminating: c.terminating}}
	}
	resource := c.resource
	if resource == "" {
		resource = configMap
	}
	b := newBench(pairing.Defaults(true), resource, objects...)
	b.beat(base)
	b.deliver(c.writes, func() {})
	b.feed(c.events...)
	b.goOn(base, hoursClosed)
	return b
}

// What the webhook delivered already changes nothing when a file brings it again, however long ago it was.
func TestImportOfWhatIsKnown(t *testing.T) {
	for _, c := range allCases() {
		t.Run(c.name, func(t *testing.T) {
			b := benchAfter(c)
			files := slices.Clone(c.events)
			for i := range files {
				files[i] = imported(files[i])
			}
			if got := b.bring(true, hoursClosed, files...); len(got) != none {
				t.Errorf("entries = %+v, want none", got)
			}
		})
	}
}

// A file may hold events of status-only writes the ledger has only a count of, and of requests that changed nothing.
func TestImportOpensNoFalseGap(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
	for i := afterV12; i < afterV12+four; i++ {
		b.write(statusWrite(strconv.Itoa(i-1), strconv.Itoa(i)), base.Add(time.Duration(i)*time.Second))
		b.feed(ev("s"+strconv.Itoa(i), bob, model.VerbPatch, sub(model.SubStatus), resp(objUID, strconv.Itoa(i)), at(i*10-one)))
	}
	b.write(modified(v15, v16, bumped("")), base.Add(time.Minute))
	b.goOn(base, hoursClosed)
	b.disk.journal = pairing.Journal{}
	status := func(id string, version string, steps int) model.Event {
		return imported(ev(id, carol, model.VerbPatch, sub(model.SubStatus), resp(objUID, version), at(steps)))
	}
	const by13, by14 = 129, 139
	got := b.bring(true, hoursClosed, status("f1", v13, by13), status("f2", v14, by14),
		imported(ev("f3", carol, model.VerbPatch, pol(v13, objUID), at(by14+one))),
		imported(ev("f4", carol, model.VerbUpdate, client(v16), resp(objUID, v16), at(perMinute+afterSkew))))
	if len(got) != none {
		t.Errorf("entries = %+v, want none", got)
	}
}

// Without a live input no write was judged, so an import tells only what its events prove.
func TestImportWithoutALiveInput(t *testing.T) {
	b := &bench{engine: pairing.New(pairing.Defaults(false), t0), resource: configMap, seqs: map[string]uint64{}}
	b.list(producer, releases.OpenStart, time.Time{}, t0, true, listedObject())
	b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
	b.write(modified(v11, v12, bumped("")), base.Add(two*time.Second))
	for now := base; now.Before(hoursClosed); now = now.Add(time.Minute) {
		b.progress(now)
		b.tick(now)
	}
	if len(b.out) != none {
		t.Fatalf("entries = %+v, want none before the import", b.out)
	}
	put := imported(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	if got := b.bring(false, hoursClosed, put); len(got) != one || got[none].Type != model.EntryVerdict {
		t.Errorf("entries = %+v, want one verdict", got)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: alice})
	if got := b.bring(false, hoursClosed, put); len(got) != none {
		t.Errorf("the second import says %+v, want nothing", got)
	}
}

func TestImportIsNoProgressOfTheLiveInput(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	file := imported(ev(eventA, alice, model.VerbPatch, pol(v10, objUID), at(30*perMinute)))
	b.feed(file)
	if got := b.engine.Position(); !got.Equal(base) {
		t.Errorf("position = %s, want %s", got, base)
	}
	// The write that follows waits for the webhook, however far the file goes.
	b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
	b.tick(base.Add(8 * time.Minute))
	if got := outcomes(b, row11); len(got) != none {
		t.Errorf("outcomes = %v, want none yet", got)
	}
}

// Two requests may carry one ID, which the client chooses; the same request sent twice is one.
func TestRepeatedAuditID(t *testing.T) {
	create := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless())
	first, second := created(objUID, v11), created(newUID, v20)
	first.Name, second.Name = firstName, secondName
	other := ev(eventA, bob, model.VerbCreate, code(http.StatusCreated), nameless(), at(one))
	for name, c := range map[string]struct {
		again model.Event
		want  want
	}{
		"the same request":  {create, want{row: row20, outcome: model.OutcomeAuditGap}},
		"from a file":       {imported(create), want{row: row20, outcome: model.OutcomeAuditGap}},
		"another request's": {other, want{row: row20, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(pairing.Defaults(true), configMap)
			b.beat(base)
			b.deliver([]releases.Write{first, second}, func() {})
			b.feed(create, c.again)
			b.goOn(base, hoursClosed)
			matches(t, collect(b.out).verdicts[row20], c.want)
		})
	}
}

// A status-only write that showed a gap is in the ledger only as the row of that gap.
func TestImportClosesTheGapOfAStatusWrite(t *testing.T) {
	b := benchAfter(scenario{listed: true, writes: []releases.Write{statusWrite(v10, v11)}})
	b.disk.journal = pairing.Journal{}
	b.bring(true, hoursClosed, imported(ev(eventA, alice, model.VerbPatch, sub(model.SubStatus), pol(v10, objUID))))
	if got := outcomes(b, row11); !slices.Equal(got, []string{model.OutcomeAuditGap, model.OutcomeProven}) {
		t.Errorf("outcomes = %v, want the gap, then proven", got)
	}
}

// Objects the events do not name stay as they are, also in the hours around them and long before.
func TestImportLeavesOtherObjectsAlone(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	for i, name := range []string{firstName, objName, secondName} {
		w := created("n"+strconv.Itoa(i), strconv.Itoa(20+i))
		w.Name = name
		b.write(w, base.Add(time.Duration(i)*time.Hour))
	}
	b.list(producer, releases.OpenRelist, base.Add(50*time.Minute), base.Add(51*time.Minute), true, listedObject())
	b.goOn(base, base.Add(4*time.Hour))
	b.disk.append(model.Entry{Type: model.EntryAudit,
		Event: &model.Event{ID: eventB, Resource: configMap, Namespace: elsewhere, Received: base.Add(time.Hour)}})
	create := ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), resp("n1", "21"), at(60*perMinute-two))
	got := b.bring(true, base.Add(day), imported(create))
	if len(got) != one || got[none].Verdict.Row != "n1@21" || got[none].Verdict.Outcome != model.OutcomeProven {
		t.Errorf("entries = %+v, want n1@21 proven", got)
	}
}

// Requests for versions the watch missed may have made a write, which is a guess. What a late event proves replaces it, and
// moves no other guess.
func TestExactLateEventReplacesAGuess(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.feed(ev(eventA, alice, model.VerbPatch, pol("5", objUID)))
	b.write(modified(v10, v11), base.Add(5*time.Minute))
	b.write(modified(v11, v12), base.Add(6*time.Minute))
	now := base.Add(time.Hour)
	b.goOn(base, now)
	for _, late := range []model.Event{
		ev(eventB, carol, model.VerbPatch, pol("6", objUID), at(one)),
		ev(eventC, bob, model.VerbPatch, pol(v11, objUID), at(6*perMinute)),
		ev("audit-d", bob, model.VerbPatch, pol(v10, objUID), at(5*perMinute)),
	} {
		b.bring(true, now, late)
	}
	first, second := outcomes(b, row11), outcomes(b, row12)
	if want := []string{model.OutcomeApproximate, model.OutcomeProven}; !slices.Equal(first, want) {
		t.Errorf("first write: outcomes = %v, want %v", first, want)
	}
	if want := []string{model.OutcomeAuditGap, model.OutcomeApproximate, model.OutcomeProven}; !slices.Equal(second, want) {
		t.Errorf("second write: outcomes = %v, want %v", second, want)
	}
	matches(t, collect(b.out).verdicts[row11], want{row: row11, outcome: model.OutcomeProven, author: bob})
}
