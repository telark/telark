package harness_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
)

const (
	approximate = "approximate"
	contradicts = "but the verdict is"
	unnamed     = "nobody is named"

	// The versions of the one object.
	created = "1"
	missed  = "2"
	deleted = "3"

	// The minutes of what happened.
	createdAt, leftAt, missedAt, backAt, deletedAt, downAt, upAt = 1, 5, 6, 7, 10, 20, 21
)

// ledgerOf is one object made, changed while discovery was away, and ended by a finalizer. The exporter restarted once.
func ledgerOf(t *testing.T) (*harness.History, []harness.Change) {
	t.Helper()
	begin := time.Now()
	at := func(minutes int) time.Time { return begin.Add(time.Duration(minutes) * time.Minute) }
	list := func(producer string, objects ...releases.Object) harness.Entry {
		return harness.Entry{Type: "stream", Record: &releases.Record{
			Kind: releases.KindOpen, Producer: producer, Resource: workloads, Last: true, Objects: objects,
		}}
	}
	write := func(version string) harness.Entry {
		return harness.Entry{Type: entryWrite, Record: &releases.Record{Resource: workloads, Write: &releases.Write{UID: web, Version: version}}}
	}
	verdict := func(version, outcome, author, requester string, possible ...string) harness.Entry {
		return harness.Entry{Verdict: &harness.Verdict{
			Row: web + "@" + version, Outcome: outcome, Author: author, Requester: requester, Candidates: possible,
		}}
	}
	change := func(event, version string, minutes int, author, requester string) harness.Change {
		number, err := strconv.ParseUint(version, decimal, bits)
		if err != nil {
			t.Fatal(err)
		}
		return harness.Change{
			Resource: workloads, Name: web, UID: web, Event: event, Version: number, At: at(minutes),
			Hands: harness.Hands{Author: author, Requester: requester, Sure: requester == ""},
		}
	}
	history := &harness.History{
		Downs: []harness.Downtime{{From: at(downAt), To: at(upAt)}},
		Entries: []harness.Entry{
			list("first"), write(created), verdict(created, proven, harness.AdminName, ""),
			list("second", releases.Object{Name: web, UID: web, Version: missed}), verdict(missed, watchGap, harness.WriterName, ""),
			{Gap: &harness.Gap{Kind: "restart", Producer: "second", Resource: workloads, Start: at(leftAt), End: at(backAt)}},
			{Gap: &harness.Gap{Kind: objectGap, Resource: workloads, UID: web, From: created, To: missed}},
			write(deleted), verdict(deleted, approximate, "", harness.AdminName, harness.WriterName),
			{Gap: &harness.Gap{Kind: "exporter-down", Start: at(downAt), End: at(upAt)}},
		},
	}
	return history, []harness.Change{
		change(releases.EventAdded, created, createdAt, harness.AdminName, ""),
		change(releases.EventModified, missed, missedAt, harness.WriterName, ""),
		change(releases.EventDeleted, deleted, deletedAt, harness.WriterName, harness.AdminName),
	}
}

func TestComparisonOfALedgerWithTheTrueHistory(t *testing.T) {
	t.Parallel()
	history, changes := ledgerOf(t)
	if problems := history.Compare(changes); len(problems) != none {
		t.Fatalf("a true ledger gives the problems %q", problems)
	}
	checkComparison(t, history, changes, none)

	const made, unjudged, changed, objectTold, ended, downTold = 1, 2, 4, 6, 8, 9
	for name, test := range map[string]struct {
		spoil func(*harness.History)
		want  string
	}{
		"an empty ledger":     {func(h *harness.History) { h.Entries = nil }, "discovery was not away"},
		"a write twice":       {func(h *harness.History) { h.Entries = append(h.Entries, h.Entries[made]) }, "recorded 2 times"},
		"no verdict":          {func(h *harness.History) { h.Entries = slices.Delete(h.Entries, unjudged, unjudged+one) }, "no verdict"},
		"nobody named":        {func(h *harness.History) { h.Entries[unjudged].Verdict.Author = "" }, unnamed},
		"an unlisted remover": {func(h *harness.History) { h.Entries[ended].Verdict.Candidates = nil }, unnamed},
		"only a possible creator": {func(h *harness.History) {
			h.Entries[unjudged].Verdict.Author, h.Entries[unjudged].Verdict.Candidates = "", []string{harness.AdminName}
		}, unnamed},
		"a wrong author in a gap": {func(h *harness.History) { h.Entries[changed].Verdict.Author = harness.AdminName }, contradicts},
		"a missed change": {
			func(h *harness.History) { h.Entries = slices.Delete(h.Entries, objectTold, objectTold+one) }, "no gap tells of this object",
		},
		"a named finalizer":  {func(h *harness.History) { h.Entries[ended].Verdict.Author = harness.WriterName }, contradicts},
		"a wrong requester":  {func(h *harness.History) { h.Entries[ended].Verdict.Requester = harness.WriterName }, contradicts},
		"a false downtime":   {func(h *harness.History) { h.Downs = nil }, "the exporter ran in the gap"},
		"an untold downtime": {func(h *harness.History) { h.Entries = h.Entries[:downTold] }, "the exporter was down from"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			history, changes := ledgerOf(t)
			test.spoil(history)
			if problems := history.Compare(changes); !strings.Contains(strings.Join(problems, "\n"), test.want) {
				t.Errorf("problems = %q, want one with %q", problems, test.want)
			}
		})
	}
}
