package pairing

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (e *Engine) tally(g *group, w *write) {
	v := w.result
	told := w.counted || w.stored != nil || g.issued[w.row()] != noText
	if w.record == nil || !w.link.statusOnly || !counted(v.Outcome) || told {
		return
	}
	key := countKey{
		object: g.key, uid: w.uid, author: v.Author, outcome: v.Outcome, file: v.File, hour: w.at.Truncate(hour).Unix(),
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
		delete(e.counts, key)
	}
	maps.DeleteFunc(e.judged, func(hourSec int64, _ map[string]struct{}) bool {
		return time.Unix(hourSec, none).Add(hour * retainHours).Before(mark)
	})
	past := func(_ string, stage time.Time) bool { return stage.Before(e.horizon()) }
	maps.DeleteFunc(e.ids, past)
	maps.DeleteFunc(e.audits, past)
}

func (e *Engine) remember(w *write) {
	hourSec := e.heard.Truncate(hour).Unix()
	if e.judged[hourSec] == nil {
		e.judged[hourSec] = map[string]struct{}{}
	}
	e.judged[hourSec][w.row()] = struct{}{}
}

func (e *Engine) remembers(rec *releases.Record) bool {
	for _, rows := range e.judged {
		if _, done := rows[rec.Write.UID+rowVersion+rec.Write.Version]; done {
			return true
		}
	}
	return false
}
