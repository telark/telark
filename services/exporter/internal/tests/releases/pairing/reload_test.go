package pairing_test

import (
	"cmp"
	"slices"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	often    = 10 * time.Second
	killedAt = 5 * time.Minute
	startsAt = killedAt + 30*time.Second
	v21      = "21"
	three    = 3
)

// Discovery was killed and is back, but its list is not compared yet: the old producer may only be late.
func unsettledCases() []gapCase {
	came := func(steps int, w releases.Write) told {
		return wrote(other, startsAt+time.Duration(steps+one)*often, w)
	}
	status := statusWrite(v20, v21)
	status.UID = newUID
	went := releases.Write{Name: objName, UID: newUID, Version: v21, Previous: v20, Event: releases.EventDeleted}
	gap := func(to string) model.Gap {
		g := objectGap(objUID, v11, to)
		g.Start, g.End = after(killedAt), after(startsAt)
		return g
	}
	cases := []gapCase{
		{name: "a status write followed the list", records: []told{came(none, statusWrite(v13, v14))}, gaps: []model.Gap{gap(v13)}},
		{name: "the listed object was replaced since", records: []told{
			came(none, releases.Write{Name: objName, UID: objUID, Version: v14, Previous: v13, Event: releases.EventDeleted}),
			came(none, recreated()), came(one, status)}, gaps: []model.Gap{gap(v13)}},
		{name: "the object went and a new one has a status", records: []told{came(none, recreated()), came(one, status)},
			gaps: []model.Gap{gap("")}},
		{name: "the object went and a new one went too", records: []told{came(none, recreated()), came(one, went)},
			gaps: []model.Gap{gap("")}},
	}
	for i := range cases {
		c := &cases[i]
		var listed []releases.Object
		if c.gaps[none].To != "" {
			listed = append(listed, object(objUID, v13))
		}
		c.until = map[string]time.Duration{producer: killedAt, other: always}
		c.records = append([]told{wrote(producer, killedAt-time.Minute, modified(v10, v11)),
			opens(other, releases.OpenStart, none, startsAt, listed...)}, c.records...)
		c.gaps = append(c.gaps, streamGap(model.GapRestart, other, killedAt, startsAt))
	}
	return cases
}

func TestListComparedAfterARestart(t *testing.T) {
	order := func(a, b model.Gap) int { return cmp.Compare(a.Kind, b.Kind) }
	seen := int((startsAt + 3*often) / often)
	for _, c := range unsettledCases() {
		plain := c.run(often)
		slices.SortFunc(plain.gaps, order)
		slices.SortFunc(c.gaps, order)
		if !slices.Equal(plain.gaps, c.gaps) {
			t.Errorf("%s: gaps = %+v\nwant   %+v", c.name, plain.gaps, c.gaps)
		}
		for _, r := range slices.Concat(modes(seen+one), modes(seen+one, seen+two), modes(seen, seen+four)) {
			t.Run(c.name+"/"+r.String(), func(t *testing.T) { sameLedger(t, c.runWith(often, r), plain) })
		}
	}
}

// A record that came again is the last of its producer until after the next restart: it was not lost.
func TestSecondRestartLosesNoRecord(t *testing.T) {
	for _, indexed := range []bool{false, true} {
		b := started(listedObject())
		next := b.disk.ticks + two
		b.disk.restarts = restarts{ticks: []int{next, next + two}, torn: true, indexed: indexed}
		b.tick(base)
		b.progress(base)
		b.write(modified(v10, v11), base.Add(time.Second))
		for i := range next {
			b.tick(base.Add(time.Duration(i+one) * often))
		}
		b.goOn(base.Add(time.Minute), base.Add(time.Hour))
		if got := collect(b.out).gaps; len(got) != none {
			t.Errorf(wantNone, got)
		}
	}
}

// What two replicas saw of one hole: the second list is here first, and one of them comes in two parts.
func TestListsOutOfOrderAcrossARestart(t *testing.T) {
	first := opens(producer, releases.OpenRelist, killedAt, startsAt, releases.Object{Name: firstName, UID: newUID, Version: v20})
	first.rec.Last, first.late = false, three*often
	rest := opens(producer, releases.OpenRelist, killedAt, startsAt, object(objUID, v11))
	rest.late = first.late + two*often
	c := gapCase{until: both(), records: []told{
		first, rest, opens(other, releases.OpenRelist, killedAt, startsAt+often, append(first.rec.Objects, rest.rec.Objects...)...),
		wrote(other, startsAt+two*often, modified(v11, v12)),
	}}
	created := objectGap(newUID, "", v20)
	created.Name = firstName
	want := []model.Gap{objectGap(objUID, v10, v11), created, streamGap(model.GapRelist, producer, killedAt, startsAt),
		streamGap(model.GapRelist, other, killedAt, startsAt+often)}
	for i := range want {
		if want[i].Kind == model.GapObject {
			want[i].Start, want[i].End = after(killedAt), after(startsAt)
		}
	}
	plain := c.run(often)
	if _, got, _ := facts(plain); !slices.Equal(got, second(facts(result{gaps: want}))) {
		t.Errorf("gaps = %+v\nwant   %+v", plain.gaps, want)
	}
	seen := int((startsAt+first.late)/often) + one
	points := slices.Concat(modes(seen), modes(seen+one), modes(seen+two), modes(seen, seen+one), modes(seen+one, seen+two), modes(busyUntil))
	for _, r := range points {
		t.Run(r.String(), func(t *testing.T) { sameLedger(t, c.runWith(often, r), plain) })
	}
}

func second(_, gaps []string, _ int) []string { return gaps }

// A producer's write after its new list says nothing of its old watch, also when a restart loads the write first.
func TestStatusWriteAfterAListHidesNoGap(t *testing.T) {
	status := wrote(other, startsAt+often, statusWrite(v10, v11))
	list := opens(other, releases.OpenRelist, killedAt, startsAt, listedObject())
	list.late, status.late = four*often, three*often
	c := gapCase{until: both(), records: []told{
		list, status, opens(producer, releases.OpenRelist, killedAt, startsAt+two*often, object(objUID, v11)),
	}}
	plain := c.run(often)
	if len(plain.gaps) != two {
		t.Errorf("gaps = %+v, want one of each producer", plain.gaps)
	}
	seen := int((startsAt+four*often)/often) + one
	for _, r := range slices.Concat(modes(seen), modes(seen+one), modes(seen, seen+two)) {
		t.Run(r.String(), func(t *testing.T) { sameLedger(t, c.runWith(often, r), plain) })
	}
}
