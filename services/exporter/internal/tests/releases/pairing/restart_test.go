package pairing_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

var entryOf = map[string]string{
	releases.KindWrite: model.EntryWrite, releases.KindOpen: model.EntryStream, releases.KindClose: model.EntryStream,
	releases.KindScope: model.EntryScope, releases.KindPolicy: model.EntryPolicy, releases.KindLoss: model.EntryStream,
}

const elsewhere = "elsewhere"

// restarts are the ticks after which the exporter is started again. A torn one stops before it stored where to resume, so
// everything since the tick before is sent again. An indexed one does not read the whole ledger.
type restarts struct {
	ticks   []int
	torn    bool
	indexed bool
}

type input struct {
	record *releases.Record
	event  *model.Event
	stored bool
}

type saved struct {
	Resume  *pairing.Resume
	Journal pairing.Journal
}

// disk is what outlives the exporter: the ledger, and what is stored beside it.
type disk struct {
	restarts restarts
	ticks    int
	ledger   []model.Entry
	journal  pairing.Journal
	last     saved
	before   saved
	// sent is what came in since the last tick, unacked what came in before it.
	sent    []input
	unacked []input
}

func (d *disk) append(entry model.Entry) uint64 {
	entry.Seq = uint64(len(d.ledger) + one)
	d.ledger = append(d.ledger, entry)
	return entry.Seq
}

func (b *bench) take(in input) {
	b.disk.sent = append(b.disk.sent, in)
	b.store(in)
}

func (b *bench) store(in input) {
	d := &b.disk
	if in.event != nil {
		switch {
		case in.event.Namespace == elsewhere:
			// Nothing is kept of it but how far the input has come.
		case in.stored && b.engine.InScope(in.event):
			d.append(model.Entry{Type: model.EntryAudit, Event: in.event})
		default:
			// The engine says below whether it took it.
		}
		b.engine.Event(in.event, in.stored && b.engine.InScope(in.event))
		b.journaled()
		return
	}
	var seq uint64
	told := in.record.Write != nil && b.engine.Told(in.record)
	switch {
	case !b.engine.Fresh(in.record):
		return
	case in.stored && !told:
		seq = d.append(model.Entry{Type: entryOf[in.record.Kind], Record: in.record})
	case in.record.Write != nil && !told:
		d.journal.Writes = append(d.journal.Writes, in.record)
	default:
		// The engine alone takes how far a producer has come.
	}
	b.engine.Record(in.record, seq)
	b.journaled()
}

func (b *bench) journaled() {
	b.disk.journal.Events = append(b.disk.journal.Events, b.engine.Unstored()...)
}

func (d *disk) save(e *pairing.Engine, out []model.Entry) {
	for _, entry := range out {
		d.append(entry)
	}
	d.ticks++
	d.unacked, d.sent = d.sent, nil
	// Only the two ticks before a restart are ever read back.
	if !slices.ContainsFunc(d.restarts.ticks, func(at int) bool { return at == d.ticks || at == d.ticks+one }) {
		return
	}
	since := e.OpenSince()
	d.journal.Writes = slices.DeleteFunc(slices.Clone(d.journal.Writes), func(r *releases.Record) bool { return r.At.Before(since) })
	d.journal.Events = slices.DeleteFunc(slices.Clone(d.journal.Events), func(in *model.Event) bool { return in.Received.Before(since) })
	d.before, d.last = d.last, saved{Resume: e.Resume(uint64(len(d.ledger))), Journal: d.journal}
}

func (b *bench) restart(now time.Time) {
	d := &b.disk
	if !slices.Contains(d.restarts.ticks, d.ticks) {
		return
	}
	from := d.last
	if d.restarts.torn && d.before.Resume != nil {
		from = d.before
	}
	b.reload(now, from, d.restarts.indexed)
	if d.restarts.torn {
		for _, in := range d.unacked {
			b.store(in)
		}
	}
}

func (b *bench) reload(now time.Time, from saved, indexed bool) {
	d := &b.disk
	from = copied(from)
	d.journal = from.Journal
	var index *pairing.Index
	if indexed {
		folded := pairing.NewLoader(pairing.Options{}, time.Time{}, nil, &pairing.Resume{Floor: from.Resume.Floor}, pairing.Journal{})
		for _, entry := range copied(d.ledger)[:from.Resume.Floor-one] {
			folded.Load(&entry)
		}
		index = copied(folded.Index(from.Resume.Floor-one, ""))
	}
	loader := pairing.NewLoader(pairing.Defaults(true), now, index, from.Resume, from.Journal)
	for _, entry := range copied(d.ledger) {
		if index == nil || entry.Seq > index.Seq {
			loader.Load(&entry)
		}
	}
	b.engine = loader.Engine()
}

// copied is what is read back of a stored value.
func copied[T any](v T) T {
	var out T
	raw, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		panic(err)
	}
	return out
}

// rest lets the exporter go on after a restart until everything is judged.
func (b *bench) rest(now time.Time) {
	if len(b.disk.restarts.ticks) == none {
		return
	}
	b.disk.restarts.ticks = nil
	if b.watching == nil {
		b.watching = []string{producer}
	}
	for end := now.Add(time.Hour); now.Before(end); now = now.Add(5 * time.Minute) {
		b.beat(now)
		for _, name := range b.watching {
			b.recordOf(name, &releases.Record{Kind: releases.KindProgress, At: now,
				Through: []releases.StreamPos{{Resource: b.resource, Namespace: namespace, Through: now}}}, false)
		}
		b.tick(now)
	}
}

func signature(v model.Verdict) string {
	return strings.Join(append([]string{v.Row, v.Outcome, v.Author, v.Via, v.Requester, v.Basis}, append(v.Candidates, v.Notes...)...), "|")
}

// facts is what a ledger says in the end, and how often it says anything.
func facts(r result) (rows, gaps []string, counts int) {
	for _, v := range r.verdicts {
		if v.Outcome != model.OutcomeWithdrawn {
			rows = append(rows, signature(v))
		}
	}
	for _, g := range r.gaps {
		gaps = append(gaps, fmt.Sprintf("%+v", g))
	}
	slices.Sort(rows)
	slices.Sort(gaps)
	return rows, gaps, r.counts
}

func sameLedger(t *testing.T, got, plain result) {
	t.Helper()
	rows, gaps, counts := facts(got)
	wantRows, wantGaps, wantCounts := facts(plain)
	if !slices.Equal(rows, wantRows) {
		t.Errorf("rows = %v\nwant   %v", rows, wantRows)
	}
	if !slices.Equal(gaps, wantGaps) {
		t.Errorf("gaps = %v\nwant   %v", gaps, wantGaps)
	}
	if counts != wantCounts {
		t.Errorf("counted = %d, want %d", counts, wantCounts)
	}
	if !slices.Contains(plain.told, model.OutcomeWithdrawn) && len(got.told) > len(plain.told) {
		t.Errorf("outcomes = %v, want no more than %v", got.told, plain.told)
	}
}

func modes(ticks ...int) []restarts {
	return []restarts{{ticks: ticks}, {ticks: ticks, torn: true}, {ticks: ticks, indexed: true}, {ticks: ticks, torn: true, indexed: true}}
}

// inTurn restarts at each point in one of the four modes, another one from point to point and from turn to turn, so that each
// mode still meets each point and each case. A long run has every point in every mode.
func inTurn(turn int, points ...[]int) []restarts {
	var all []restarts
	for i, at := range points {
		each := modes(at...)
		if os.Getenv(envWorlds) == "" {
			each = each[(turn+i)%len(each):][:one]
		}
		all = append(all, each...)
	}
	return all
}

func (r restarts) String() string {
	return fmt.Sprintf("after %v/torn %t/indexed %t", r.ticks, r.torn, r.indexed)
}

var (
	twice = [][]int{{1, 9}, {2, 3}, {8, 14}, {30, 77}}
	once  = []int{1, 2, 5, 8, 9, 10, 11, 16, 76, 120}
)

// restartPoints lie before the write, before its event, at and after the verdict, around the close of the hour and long after.
func restartPoints() [][]int {
	points := slices.Clone(twice)
	for _, tick := range once {
		points = append(points, []int{tick})
	}
	return points
}

func TestCaseTableAcrossARestart(t *testing.T) {
	for row, c := range allCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for i, p := range []pace{{}, {late: true}, {lateWatch: true}} {
				p.next = everyMinute
				plain := runAt(c, p)
				for _, p.restarts = range inTurn(row+i, restartPoints()[min(i, one)*7:]...) {
					t.Run(fmt.Sprintf("late %t/late watch %t/%s", p.late, p.lateWatch, p.restarts), func(t *testing.T) {
						sameLedger(t, runAt(c, p), plain)
					})
				}
			}
		})
	}
}

func TestCaseTableAcrossARestartWithFarTicks(t *testing.T) {
	for i, jump := range []time.Duration{time.Hour, day} {
		for row, c := range allCases() {
			t.Run(c.name+"/"+jump.String(), func(t *testing.T) {
				t.Parallel()
				p := pace{next: func() time.Duration { return jump }}
				plain := runAt(c, p)
				for _, p.restarts = range inTurn(row+i, []int{one}, []int{two}, []int{two + one}) {
					t.Run(p.restarts.String(), func(t *testing.T) { sameLedger(t, runAt(c, p), plain) })
				}
			})
		}
	}
}

func TestGapTableAcrossARestart(t *testing.T) {
	far := [][]int{{one}, {two}, {two + one}}
	for step, points := range map[time.Duration][][]int{time.Minute: restartPoints(), time.Hour: far, day: far} {
		for row, c := range allGapCases() {
			t.Run(c.name+"/"+step.String(), func(t *testing.T) {
				t.Parallel()
				plain := c.run(step)
				for _, r := range inTurn(row, points...) {
					t.Run(r.String(), func(t *testing.T) { sameLedger(t, c.runWith(step, r), plain) })
				}
			})
		}
	}
}

// again starts the exporter again right after a tick.
func (b *bench) again(now time.Time, indexed, torn bool) {
	b.disk.restarts = restarts{ticks: []int{b.disk.ticks + two}, indexed: indexed, torn: torn}
	b.tick(now)
	b.tick(now)
}

func eachRestart(t *testing.T, run func(t *testing.T, indexed, torn bool)) {
	for _, indexed := range []bool{false, true} {
		for _, torn := range []bool{false, true} {
			t.Run(fmt.Sprintf("indexed %t/torn %t", indexed, torn), func(t *testing.T) { run(t, indexed, torn) })
		}
	}
}

// Everything of the deletion's start is only in the index by the time the last finalizer goes.
func TestRequesterOfALongDeletionAfterARestart(t *testing.T) {
	eachRestart(t, func(t *testing.T, indexed, torn bool) {
		c := finalizerCases()[none]
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.beat(base)
		b.write(c.writes[none], base)
		b.feed(c.events[none])
		finished := base.Add(12 * time.Hour)
		b.goOn(base, finished)
		b.again(finished, indexed, torn)
		b.write(c.writes[one], finished)
		b.goOn(finished, finished.Add(time.Hour))
		matches(t, collect(b.out).verdicts[row12], want{row: row12, outcome: model.OutcomeAuditGap, requester: carol})
	})
}

// The newest version of an object may be one the ledger has only a count or a verdict of.
func TestStatusOnlyVersionIsKnownAfterARestart(t *testing.T) {
	for name, audited := range map[string]bool{"in a count": true, "in the row of a gap": false} {
		for _, hours := range []int{none, one, two, afterV12} {
			eachRestart(t, func(t *testing.T, indexed, torn bool) {
				b := newBench(pairing.Defaults(true), configMap, listedObject())
				b.beat(base)
				b.write(statusWrite(v10, v11), base.Add(time.Second))
				if audited {
					b.feed(ev(eventA, alice, model.VerbPatch, sub(model.SubStatus), pol(v10, objUID)))
				}
				now := base.Add(time.Duration(hours)*time.Hour + 20*time.Minute)
				b.goOn(base, now)
				b.again(now, indexed, torn)
				b.goOn(now, now.Add(time.Minute))
				b.write(modified(v11, v12), now.Add(time.Minute))
				steps := int(now.Add(time.Minute).Sub(base)/step) - one
				b.feed(ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(steps)))
				b.goOn(now.Add(time.Minute), now.Add(time.Hour))
				b.list(producer, releases.OpenRelist, now.Add(time.Hour-time.Minute), now.Add(time.Hour), true, object(objUID, v12))
				b.goOn(now.Add(time.Hour), now.Add(3*time.Hour))
				got := collect(b.out)
				matches(t, got.verdicts[row12], want{row: row12, outcome: model.OutcomeProven, author: bob})
				if len(got.gaps) != one || got.gaps[none].Kind != model.GapRelist {
					t.Errorf("%s, %d h: gaps = %+v, want the relist", name, hours, got.gaps)
				}
				if counted := got.counts; audited != (counted == one) || len(got.told) != two-counted {
					t.Errorf("%s, %d h: counted = %d, outcomes = %v", name, hours, counted, got.told)
				}
			})
		}
	}
}

// The hour is closed with one write, and closed again with those the watch delivered late.
func TestHourWithTwoCountsAcrossARestart(t *testing.T) {
	for restartAt := range four {
		eachRestart(t, func(t *testing.T, indexed, torn bool) {
			b := started(listedObject())
			again := func(point int) {
				if point == restartAt {
					b.again(hoursClosed, indexed, torn)
				}
			}
			writes := []releases.Write{statusWrite(v10, v11), statusWrite(v11, v12), statusWrite(v12, v13)}
			b.write(writes[none], base.Add(time.Second))
			b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, alice, model.VerbPatch, pol(v11, objUID), at(secondWrite)),
				ev(eventC, alice, model.VerbPatch, pol(v12, objUID), at(thirdWrite)))
			for now := base; now.Before(hoursClosed); now = now.Add(time.Minute) {
				b.beat(now)
				b.tick(now)
			}
			again(none)
			later := hoursClosed.Add(10 * time.Minute)
			for i, w := range writes[one:] {
				b.write(w, base.Add(time.Duration(i+two)*time.Second))
				b.beat(later)
				b.tick(later)
				again(i + one)
			}
			for i, w := range writes {
				b.recordOf(other, &releases.Record{Kind: releases.KindWrite, At: base.Add(time.Duration(i+one) * time.Second), Write: &w}, false)
			}
			again(3)
			b.goOn(later, later.Add(time.Hour))
			if got := collect(b.out); got.counts != 3 || len(got.told) != none {
				t.Errorf("restart %d: counted = %d, outcomes = %v, want 3 and none", restartAt, got.counts, got.told)
			}
		})
	}
}

// The exporter was away for so long that it reads writes and closes their hour in one go, and stops before it stored that.
func TestCountOfAnHourReadInOneGo(t *testing.T) {
	b := newBench(pairing.Defaults(true), configMap, listedObject())
	b.beat(base)
	b.deliver([]releases.Write{statusWrite(v10, v11), statusWrite(v11, v12)}, func() {})
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(secondWrite)))
	b.move(hoursClosed)
	b.disk.restarts = restarts{ticks: []int{b.disk.ticks + one}, torn: true}
	b.disk.before = saved{Resume: pairing.New(pairing.Defaults(true), t0).Resume(two)}
	b.disk.last = b.disk.before
	b.tick(hoursClosed)
	b.goOn(hoursClosed, hoursClosed.Add(3*time.Hour))
	if got := collect(b.out); got.counts != two || len(got.told) != none {
		t.Errorf("counted = %d, outcomes = %v, want 2 and none", got.counts, got.told)
	}
}

func TestSilentInputAcrossARestart(t *testing.T) {
	eachRestart(t, func(t *testing.T, indexed, torn bool) {
		b := newBench(pairing.Defaults(true), configMap, listedObject())
		b.beat(base)
		b.write(modified(v10, v11, bumped("")), base.Add(time.Second))
		silent, resumed := base.Add(time.Hour), base.Add(2*time.Hour)
		b.tick(silent)
		b.again(silent, indexed, torn)
		for now := silent; now.Before(resumed); now = now.Add(time.Minute) {
			b.tick(now)
		}
		b.disk.restarts = restarts{ticks: []int{b.disk.ticks + one}, indexed: indexed, torn: torn}
		b.feed(ev(eventA, alice, model.VerbPatch, resp(objUID, v11), at(two*60*perMinute-two)))
		b.goOn(resumed, resumed.Add(time.Hour))
		got := collect(b.out)
		if want := []model.Gap{{Kind: model.GapInput, Start: base, End: resumed}}; !slices.Equal(got.gaps, want) {
			t.Errorf("gaps = %+v, want %+v", got.gaps, want)
		}
		if !slices.Equal(got.told, []string{model.OutcomeNotVerified, model.OutcomeAuditGap}) {
			t.Errorf("outcomes = %v, want not-verified, then the gap", got.told)
		}
	})
}

// Without the place to go on from, the ledger alone keeps a verdict or a gap from being told again.
func TestLedgerAloneRepeatsNothing(t *testing.T) {
	for _, c := range allCases() {
		if c.counts > none {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			b := benchAfter(c)
			plain := collect(b.out)
			b.reload(hoursClosed, saved{Resume: &pairing.Resume{}, Journal: b.disk.journal}, false)
			b.beat(hoursClosed)
			b.goOn(hoursClosed.Add(time.Minute), hoursClosed.Add(time.Hour))
			if got := collect(b.out); !slices.Equal(got.told, plain.told) {
				t.Errorf("outcomes = %v, want %v", got.told, plain.told)
			}
		})
	}
}

// With the place to go on from lost too, a count still says which version its writes ended with.
func TestLedgerAloneKnowsTheCountedVersion(t *testing.T) {
	b := benchAfter(scenario{listed: true, writes: []releases.Write{statusWrite(v10, v11)},
		events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubStatus), pol(v10, objUID))}})
	b.reload(hoursClosed, saved{Resume: &pairing.Resume{}}, false)
	b.write(modified(v11, v12), hoursClosed)
	b.goOn(hoursClosed, hoursClosed.Add(time.Hour))
	if got := outcomes(b, row11); len(got) != none {
		t.Errorf("outcomes = %v, want no gap for the counted version", got)
	}
}

// A producer that died in the middle of its list must not hold back where a restart begins.
func TestListThatNeverEndsHoldsNothingBack(t *testing.T) {
	b := started(listedObject())
	b.list(other, releases.OpenRelist, base, base.Add(time.Minute), false, listedObject())
	b.goOn(base, base.Add(time.Hour))
	held := b.engine.Resume(uint64(len(b.disk.ledger))).Held
	b.goOn(base.Add(time.Hour), base.Add(12*time.Hour))
	last := base.Add(12 * time.Hour)
	b.write(modified(v10, v11), last)
	b.goOn(last, last.Add(time.Minute))
	got := b.engine.Resume(uint64(len(b.disk.ledger)))
	if !held.Equal(base.Add(time.Minute)) || got.Held.Before(last.Add(-time.Hour)) || got.Floor < two+one {
		t.Errorf("held since %s, then %s from entry %d, want the list, then the last hour", held, got.Held, got.Floor)
	}
}

func TestIndexOfAnotherVersionIsNotUsable(t *testing.T) {
	index := pairing.NewLoader(pairing.Options{}, t0, nil, &pairing.Resume{}, pairing.Journal{}).Index(one, "")
	if !index.Usable() {
		t.Error("the index just made is not usable")
	}
	if index.Format++; index.Usable() {
		t.Error("the index of another version is usable")
	}
}
