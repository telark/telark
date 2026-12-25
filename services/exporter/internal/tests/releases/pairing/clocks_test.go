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
	// ahead is how far one clock is ahead of the other.
	ahead = time.Second
	// longAfter is when a write is no longer held, only the state it left.
	longAfter = 40 * time.Minute
	seenOnce  = "seen-once"
)

func (r told) lateBy(d time.Duration) told {
	r.late = d
	return r
}

func auditGaps(rows ...string) []want {
	out := make([]want, len(rows))
	for i, row := range rows {
		out[i] = want{row: row, outcome: model.OutcomeAuditGap}
	}
	return out
}

// Two clocks put the records of one object in another order than its versions, or than a deletion, after which nothing comes.
func clockCases() []gapCase {
	relisted := func(name string, at time.Duration, objects ...releases.Object) told {
		return opens(name, releases.OpenRelist, stopped, at, objects...)
	}
	period := func(name string, end time.Duration) model.Gap { return streamGap(model.GapRelist, name, stopped, end) }
	v11Missed := []model.Gap{period(other, back), period(producer, back+ahead), objectGap(objUID, v10, v11)}
	behind := wrote(producer, back+step, modified(v10, v11))
	shown := opens(producer, releases.OpenRelist, back+step, back+ahead, object(objUID, v12))
	v12Missed := []model.Gap{period(other, back), streamGap(model.GapRelist, producer, back+step, back+ahead), objectGap(objUID, v11, v12)}
	once := releases.Object{Name: seenOnce, UID: newUID, Version: v20}
	onceGap := func(from, to string, end time.Duration) model.Gap {
		g := objectGap(newUID, from, to)
		g.Name, g.End = seenOnce, after(end)
		return g
	}
	followed := wrote(other, back+ahead-step, modified(v11, v12))
	return []gapCase{
		{name: "clocks/a deletion before the version it ended", until: both(), rows: auditGaps(row11, row12), records: []told{
			wrote(other, back-ahead, modified(v10, v11)).lateBy(ahead), wrote(producer, back-step, modified(v10, v11)),
			opens(producer, releases.OpenRelist, back-step, back), wrote(other, back-ahead+step, deleted(v11)).lateBy(two * ahead),
		}},
		{name: "clocks/a deletion before two lists", until: both(), rows: auditGaps(row12), records: []told{
			relisted(producer, back, listedObject()), opens(producer, releases.OpenRelist, back, back+ahead),
			wrote(other, back-step, deleted(v10)).lateBy(two * ahead),
		}},
		{name: "clocks/a deletion before a list that shows the object", until: both(), rows: auditGaps(row12), records: []told{
			relisted(producer, back, object(objUID, v11)), relisted(other, back+ahead, object(objUID, v11)),
			wrote(producer, back+ahead-step, deleted(v11)).lateBy(ahead),
		}, gaps: []model.Gap{period(producer, back), period(other, back+ahead), objectGap(objUID, v10, v11)}},
		{name: "clocks/a write before a list of an older version", until: both(), rows: auditGaps(row12), records: []told{
			relisted(other, back, object(objUID, v11)), relisted(producer, back+ahead, object(objUID, v11)), followed.lateBy(ahead),
		}, gaps: v11Missed},
		{name: "clocks/a write heard before a list of an older version", until: both(), rows: auditGaps(row12), records: []told{
			relisted(other, back, object(objUID, v11)), followed, relisted(producer, back+ahead, object(objUID, v11)),
		}, gaps: v11Missed},
		{name: "clocks/a list of a newer version before one of an older", until: both(), rows: auditGaps(row12), records: []told{
			relisted(other, back-step, object(objUID, v12)), relisted(producer, back, object(objUID, v11)),
			wrote(producer, back+step, modified(v11, v12)),
		}, gaps: []model.Gap{period(other, back-step), period(producer, back), objectGap(objUID, v10, v11)}},
		{name: "clocks/a list of a newer version after the write before it", until: both(), rows: auditGaps(row11), records: []told{
			behind, relisted(other, back, object(objUID, v12)).lateBy(two * step), shown,
		}, gaps: v12Missed},
		{name: "clocks/a list of a newer version and a late write before it", until: both(), rows: auditGaps(row11), records: []told{
			behind.lateBy(two * ahead), relisted(other, back, object(objUID, v12)), shown.lateBy(ahead),
		}, gaps: v12Missed},
		{name: "clocks/a late list between two that lack its object", until: both(), records: []told{
			relisted(other, back, listedObject()), relisted(producer, back-ahead, listedObject(), once).lateBy(two * ahead),
			opens(producer, releases.OpenRelist, back-ahead, back+ahead, listedObject()).lateBy(ahead),
		}, gaps: []model.Gap{
			period(other, back), period(producer, back-ahead), streamGap(model.GapRelist, producer, back-ahead, back+ahead),
			onceGap(v20, "", back), onceGap("", v20, back-ahead),
		}},
		{name: "clocks/a write before the one it followed", until: both(), rows: auditGaps(row11, row12), records: []told{
			wrote(other, during+ahead, modified(v10, v11)), wrote(producer, during, modified(v10, v11)).lateBy(ahead),
			wrote(producer, during+step, modified(v11, v12)).lateBy(ahead),
			opens(producer, releases.OpenRelist, longAfter-ahead, longAfter, object(objUID, v12)),
		}},
		{name: "clocks/a new object before the end of the old one", until: both(), rows: auditGaps(row12, row20), records: []told{
			wrote(other, during+ahead, deleted(v10)), wrote(producer, during+step, recreated()).lateBy(ahead),
		}},
	}
}

// What the records say has to be told, though nothing that came after them ever does.
func lastWordCases() []gapCase {
	last := opens(producer, releases.OpenRelist, stopped, back, object(objUID, v12))
	missed := []model.Gap{streamGap(model.GapRelist, producer, stopped, back), objectGap(objUID, v10, v12)}
	elsewhereOnly := []told{{name: other, at: during, rec: releases.Record{Kind: releases.KindClose}}, last}
	for at := back; at < longAfter; at += time.Minute {
		elsewhereOnly = append(elsewhereOnly, told{name: other, at: at + step, rec: releases.Record{Kind: releases.KindProgress}})
	}
	older := opens(producer, releases.OpenStart, none, none, listedObject()).lateBy(back + ahead)
	first := objectGap(objUID, v10, v12)
	first.Start = t0
	return []gapCase{
		{name: "last word/the only producer dies after its list", until: map[string]time.Duration{producer: stopped},
			records: []told{last}, gaps: missed},
		{name: "last word/both producers die", until: map[string]time.Duration{producer: stopped, other: stopped},
			records: []told{last}, gaps: missed},
		{name: "last word/the other producer no longer watches this", until: map[string]time.Duration{producer: stopped, other: during},
			records: elsewhereOnly, gaps: missed},
		{name: "last word/the first list of all comes after the second", until: map[string]time.Duration{producer: none, other: always},
			records: []told{opens(other, releases.OpenStart, none, back, object(objUID, v12)), older},
			gaps:    []model.Gap{streamGap(model.GapRestart, other, none, back), first}},
	}
}

// An older list says what was there before the first one that came in, however long ago that one was compared with nothing.
func lateFirstListCases() []gapCase {
	dead, alive := map[string]time.Duration{producer: none, other: always}, both()
	late := func(objects ...releases.Object) told {
		return opens(producer, releases.OpenStart, none, none, objects...).lateBy(settled)
	}
	shown := func(objects ...releases.Object) told { return opens(other, releases.OpenStart, none, back, objects...) }
	missed := func(from, to string) []model.Gap {
		g := objectGap(objUID, from, to)
		g.Start = t0
		return []model.Gap{streamGap(model.GapRestart, other, none, back), g}
	}
	catchesUp := func(records ...told) []told {
		records = slices.Concat(records, goesOn(producer, time.Minute, 3*time.Hour, settled), goesOn(other, back+time.Minute, 4*time.Hour, none))
		slices.SortStableFunc(records, func(a, b told) int { return cmp.Compare(a.at+a.late, b.at+b.late) })
		return records
	}
	follows := wrote(other, back+step, modified(v11, v12))
	return []gapCase{
		{name: "late first list/a creation", until: dead, records: []told{shown(listedObject()), late()}, gaps: missed("", v10)},
		{name: "late first list/an update", until: dead, records: []told{shown(object(objUID, v11)), late(listedObject())}, gaps: missed(v10, v11)},
		{name: "late first list/a deletion", until: dead, records: []told{shown(), late(listedObject())}, gaps: missed(v10, "")},
		{name: "late first list/an update before live records", until: dead, rows: auditGaps(row12),
			records: []told{shown(object(objUID, v11)), follows, late(listedObject())}, gaps: missed(v10, v11)},
		{name: "late first list/nothing changed", until: dead, records: []told{shown(listedObject()), late(listedObject())},
			gaps: missed("", "")[:one]},
		{name: "late first list/a creation its producer tells of", until: alive, whole: true, rows: auditGaps(objUID + "@" + v10),
			records: catchesUp(shown(listedObject()), late(), wrote(producer, during, created(objUID, v10)).lateBy(settled))},
		{name: "late first list/a deletion its producer tells of", until: alive, whole: true, rows: auditGaps(row12),
			records: catchesUp(shown(), late(listedObject()), wrote(producer, during, deleted(v10)).lateBy(settled))},
		{name: "late first list/a first install", until: alive, records: []told{
			opens(other, releases.OpenStart, none, ahead, listedObject()),
			opens(producer, releases.OpenStart, none, none, listedObject()).lateBy(back),
		}},
	}
}

func allGapCases() []gapCase {
	return slices.Concat(relistCases(), sharedWatchCases(), restartCases(), lostCases(), namespaceCases(), listedVersionCases(), clockCases(),
		lastWordCases(), lateFirstListCases())
}

// The list that no longer shows the object was compared before the one that does came in, and nothing comes after that.
func TestAnObjectOnlyTheLateListOfADeadProducerShows(t *testing.T) {
	c := gapCase{until: map[string]time.Duration{producer: back + two*time.Minute, other: none}, records: []told{
		opens(producer, releases.OpenRelist, stopped, back), opens(other, releases.OpenStart, none, during, object(newUID, v20)).lateBy(stopped),
	}}
	want := objectGap(newUID, v20, "")
	want.Start = after(during)
	lateList := int((during + stopped) / time.Minute)
	for _, r := range append(modes(lateList+two), restarts{}) {
		t.Run(r.String(), func(t *testing.T) {
			if got := c.runWith(time.Minute, r).gaps; !slices.Contains(got, want) {
				t.Errorf("gaps = %+v, want one of %+v", got, want)
			}
		})
	}
}

// The exporter starts again around the arrival of that list: with or without its entry in what was saved, compared or not yet.
func TestALateFirstListAcrossARestart(t *testing.T) {
	for _, c := range lateFirstListCases() {
		t.Run(c.name, func(t *testing.T) {
			_, want, _ := facts(c.run(time.Minute))
			for tick := int(settled/time.Minute) - one; tick < int(settled/time.Minute)+inTen+four; tick++ {
				for _, r := range modes(tick) {
					t.Run(r.String(), func(t *testing.T) {
						if _, got, _ := facts(c.runWith(time.Minute, r)); !slices.Equal(got, want) {
							t.Errorf("gaps = %v\nwant   %v", got, want)
						}
					})
				}
			}
		})
	}
}
