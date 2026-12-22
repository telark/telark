package pairing

import (
	"cmp"
	"slices"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (e *Engine) tally(g *group, w *write) {
	v := w.result
	if w.record == nil || !w.link.statusOnly || !counted(v.Outcome) || g.issued[w.row()] != noText {
		return
	}
	key := countKey{
		object: g.key, uid: w.uid, author: v.Author, outcome: v.Outcome, file: v.File, hour: w.at.Truncate(hour).Unix(),
	}
	if _, done := e.counted[key]; done {
		return
	}
	c, ok := e.counts[key]
	if !ok {
		c = &model.Count{
			Group: g.key.stream.Group, Resource: g.key.stream.Resource, Namespace: g.key.stream.Namespace, Name: g.key.name,
			UID: w.uid, Author: v.Author, Outcome: v.Outcome, File: v.File, First: w.version, From: w.at,
		}
		e.counts[key] = c
	}
	c.Writes++
	c.Last, c.To = w.version, w.at
}

// closeHours writes the counts of an hour once each of its writes has its last verdict.
func (e *Engine) closeHours(mark time.Time) {
	if mark.IsZero() {
		return
	}
	var due []countKey
	for key := range e.counts {
		if end := time.Unix(key.hour, none).Add(hour + e.opts.Keep + e.margin()); end.Before(mark) {
			due = append(due, key)
		}
	}
	slices.SortFunc(due, func(a, b countKey) int {
		return cmp.Or(cmp.Compare(a.hour, b.hour), a.object.compare(b.object), cmp.Compare(a.uid, b.uid),
			cmp.Compare(a.author, b.author), cmp.Compare(a.outcome, b.outcome))
	})
	for _, key := range due {
		e.out = append(e.out, model.Entry{Type: model.EntryCount, Count: e.counts[key]})
		e.counted[key] = struct{}{}
		delete(e.counts, key)
	}
	for key := range e.counted {
		if time.Unix(key.hour, none).Add(hour * retainHours).Before(mark) {
			delete(e.counted, key)
		}
	}
}

// OpenSince is the start of the oldest hour whose counts are not in the ledger yet: until then its writes must be kept.
func (e *Engine) OpenSince() time.Time {
	oldest := e.now.Truncate(hour)
	for key := range e.counts {
		if at := time.Unix(key.hour, none); at.Before(oldest) {
			oldest = at
		}
	}
	for _, g := range e.groups {
		for _, w := range g.writes {
			if w.record != nil && !w.frozen && w.at.Before(oldest) {
				oldest = w.at.Truncate(hour)
			}
		}
	}
	return oldest
}
