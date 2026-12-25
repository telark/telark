package pairing_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

// Nothing but the names of the users is known here, so each of them is listed, whichever event comes first or late.
func TestEveryPossibleUserIsListed(t *testing.T) {
	first, second := created(objUID, v11), created(newUID, v20)
	first.Name, second.Name = firstName, secondName
	patch := func(id, user string, opts ...option) model.Event { return ev(id, user, model.VerbPatch, opts...) }
	create := func(id, user string, opts ...option) model.Event {
		return ev(id, user, model.VerbCreate, append(opts, code(http.StatusCreated), nameless())...)
	}
	for name, c := range map[string]struct {
		request func(id, user string, opts ...option) model.Event
		writes  []releases.Write
		rows    []string
	}{
		"one patched":   {patch, []releases.Write{modified(v10, v11)}, []string{row11}},
		"two patched":   {patch, []releases.Write{modified(v10, v11), modified(v11, v12)}, []string{row11, row12}},
		"one generated": {create, []releases.Write{first}, []string{row11}},
		"two generated": {create, []releases.Write{first, second}, []string{row11, row20}},
	} {
		byAlice, byBob := c.request(eventA, alice), c.request(eventB, bob, at(beforeSkew))
		for i, events := range [][]model.Event{{byAlice, byBob}, {byBob, byAlice}} {
			for _, late := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/order %d/late %t", name, i, late), func(t *testing.T) {
					b := newBench(pairing.Defaults(true), configMap, listedObject())
					b.beat(base)
					b.deliver(c.writes, func() { b.feed(events[none]) })
					judged := base.Add(7 * time.Minute)
					if late {
						b.move(judged)
						b.tick(judged)
					}
					b.feed(events[one])
					for now := judged; now.Before(base.Add(time.Hour)); now = now.Add(time.Minute) {
						b.move(now)
						b.tick(now)
					}
					for _, id := range c.rows {
						matches(t, collect(b.out).verdicts[id], want{row: id, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}})
					}
				})
			}
		}
	}
}

func statusWrite(previous, version string) releases.Write {
	w := modified(previous, version)
	w.StatusOnly = true
	return w
}

// The audit input is far ahead of the watch, so the hour is closed while some of its writes are still on their way.
func TestStatusWritesAfterTheirHourAreCountedOnce(t *testing.T) {
	b := started(listedObject())
	first, second, third := statusWrite(v10, v11), statusWrite(v11, v12), statusWrite(v12, v13)
	b.write(first, base.Add(time.Second))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)), ev(eventB, alice, model.VerbPatch, pol(v11, objUID), at(secondWrite)),
		ev(eventC, alice, model.VerbPatch, pol(v12, objUID), at(thirdWrite)))
	for now := base; now.Before(hoursClosed); now = now.Add(time.Minute) {
		b.beat(now)
		b.tick(now)
	}
	if got := collect(b.out); got.counts != one || len(got.told) != none {
		t.Fatalf("once the hour is closed: counted = %d, outcomes = %v, want 1 and none", got.counts, got.told)
	}
	for i, w := range []releases.Write{second, third} {
		seen := base.Add(time.Duration(i+two) * time.Second)
		b.write(w, seen)
		b.tick(hoursClosed)
		b.recordOf(other, &releases.Record{Kind: releases.KindWrite, At: seen, Write: &w}, false)
		b.tick(hoursClosed)
	}
	if got := collect(b.out); got.counts != two+one || len(got.told) != none {
		t.Errorf("counted = %d, outcomes = %v, want 3 and none", got.counts, got.told)
	}
}

// The other producer comes back after the write was judged and let go of.
func TestStatusWriteToldAgainAfterItsHour(t *testing.T) {
	b := started(listedObject())
	w := statusWrite(v10, v11)
	b.write(w, base.Add(time.Second))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	for now := base; now.Before(hoursClosed); now = now.Add(time.Minute) {
		b.move(now)
		b.tick(now)
	}
	b.recordOf(other, &releases.Record{Kind: releases.KindWrite, At: base.Add(time.Second), Write: &w}, false)
	b.tick(hoursClosed)
	if got := collect(b.out); got.counts != one || len(got.told) != none {
		t.Errorf("counted = %d, outcomes = %v, want 1 and none", got.counts, got.told)
	}
}

// A slow producer may repeat any write, long after its verdict.
func TestJudgedWriteToldAgain(t *testing.T) {
	b := started(listedObject())
	b.write(modified(v10, v11), base.Add(time.Second))
	b.feed(ev(eventA, alice, model.VerbPatch, pol(v10, objUID)))
	for now := base; now.Before(hoursClosed); now = now.Add(time.Minute) {
		b.move(now)
		b.tick(now)
	}
	b.otherWrite(modified(v10, v11), base.Add(time.Second))
	b.tick(hoursClosed)
	if got := collect(b.out).told; !slices.Equal(got, []string{model.OutcomeProven}) {
		t.Errorf("outcomes = %v, want proven once", got)
	}
}
