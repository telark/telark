package pairing

import (
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

var gapKinds = map[string]string{
	releases.OpenStart:     model.GapRestart,
	releases.OpenNamespace: model.GapNamespace,
	releases.OpenRelist:    model.GapRelist,
	releases.OpenJump:      model.GapRelist,
	releases.OpenLost:      model.GapSequence,
}

func (e *Engine) advance(key streamKey, producer string, through time.Time) {
	if f, ok := e.stream(key).feeds[producer]; ok && through.After(f.through) {
		f.through = through
	}
}

func (e *Engine) closeFeed(rec *releases.Record) {
	if f, ok := e.stream(keyOf(rec)).feeds[rec.Producer]; ok {
		f.closed, f.through = true, rec.At
	}
}

func (e *Engine) open(rec *releases.Record) {
	key := keyOf(rec)
	s := e.stream(key)
	op := s.opening(rec.Producer)
	for _, o := range rec.Objects {
		op.objects[o.Name] = o
	}
	if !rec.Last {
		return
	}
	op.complete, op.kind = true, gapKinds[rec.Reason]
	op.period = period{start: s.before(rec), end: rec.At}
	if s.first.IsZero() {
		s.first = rec.At
		if rec.Reason == releases.OpenNamespace {
			s.first = rec.Since
		}
	}
	s.feeds[rec.Producer] = &feed{opened: rec.At, through: rec.At}
	for name, o := range op.objects {
		if g, ok := e.groups[objectKey{stream: key, name: name}]; ok {
			g.learn(o.UID, o.Version, rec.At)
		}
	}
}

func (s *stream) opening(producer string) *opening {
	for _, op := range s.opens {
		if op.producer == producer && !op.complete {
			return op
		}
	}
	op := &opening{producer: producer, objects: map[string]releases.Object{}}
	s.opens = append(s.opens, op)
	return op
}

// before is when the watch was last known to work. It stays zero for the first list ever: nothing was missed then.
func (s *stream) before(rec *releases.Record) time.Time {
	if rec.Reason != releases.OpenStart {
		return rec.Since
	}
	var last time.Time
	for _, f := range s.feeds {
		if f.through.After(last) {
			last = f.through
		}
	}
	return last
}

func (e *Engine) settle(key streamKey, s *stream) {
	var kept []*opening
	for _, op := range s.opens {
		if op.complete && e.passed(s, op.producer, op.period.end) {
			e.resolve(key, s, op)
			continue
		}
		kept = append(kept, op)
	}
	s.opens = kept
	s.gaps = slices.DeleteFunc(s.gaps, func(p period) bool { return p.end.Before(e.horizon().Add(-e.opts.Keep)) })
}

// passed reports whether every live producer but one has told all it saw up to at.
func (e *Engine) passed(s *stream, but string, at time.Time) bool {
	need := at.Add(e.opts.Lag)
	for name, f := range s.feeds {
		if name != but && !f.closed && f.through.Before(need) && e.now.Sub(f.through) <= e.opts.Stale {
			return false
		}
	}
	return true
}

func (e *Engine) resolve(key streamKey, s *stream, op *opening) {
	missed := !op.period.start.IsZero() && !e.watched(s, op)
	if missed {
		s.gaps = append(s.gaps, op.period)
		e.gap(&model.Gap{
			Kind: op.kind, Producer: op.producer, Group: key.Group, Resource: key.Resource, Namespace: key.Namespace,
			Start: op.period.start, End: op.period.end,
		})
	}
	compare := !op.period.start.IsZero() && op.kind != model.GapNamespace
	for _, name := range slices.Sorted(maps.Keys(op.objects)) {
		e.compare(objectKey{stream: key, name: name}, s, op, compare)
	}
	for _, name := range slices.Sorted(maps.Keys(s.tips)) {
		t := s.tips[name]
		if _, listed := op.objects[name]; listed || t.At.After(op.period.end) {
			continue
		}
		e.vanished(objectKey{stream: key, name: name}, t, op, compare)
		delete(s.tips, name)
	}
}

// watched reports whether another producer followed the stream through the whole period, with no record of it missing.
func (e *Engine) watched(s *stream, op *opening) bool {
	for name, f := range s.feeds {
		p := e.producers[name]
		if name == op.producer || p == nil || f.opened.After(op.period.start) || f.through.Before(op.period.end) {
			continue
		}
		if p.broken.Before(op.period.start) {
			return true
		}
	}
	return false
}

func (e *Engine) compare(key objectKey, s *stream, op *opening, tell bool) {
	o, t := op.objects[key.name], s.tips[key.name]
	if t.UID == o.UID && t.Version == o.Version || e.knows(key, o.UID, o.Version) {
		return
	}
	if t.At.After(op.period.end) && t.UID == o.UID {
		return
	}
	if t.UID != noText && t.UID != o.UID {
		e.vanished(key, t, op, tell)
	}
	s.tips[key.name] = tip{UID: o.UID, Version: o.Version, Terminating: o.Terminating, At: op.period.end}
	if tell {
		g := &model.Gap{UID: o.UID, To: o.Version}
		if t.UID == o.UID {
			g.From = t.Version
		}
		e.unwatched(key, g, op)
	}
}

// knows looks for a delivered write: what the list itself taught does not count.
func (e *Engine) knows(key objectKey, uid, version string) bool {
	g, ok := e.groups[key]
	return ok && slices.ContainsFunc(g.writes, func(w *write) bool { return w.uid == uid && w.version == version })
}

func (e *Engine) vanished(key objectKey, t tip, op *opening, tell bool) {
	if g, ok := e.groups[key]; ok {
		g.learn(t.UID, noText, op.period.end).deleted = true
	}
	if tell {
		e.unwatched(key, &model.Gap{UID: t.UID, From: t.Version}, op)
	}
}

func (e *Engine) unwatched(key objectKey, g *model.Gap, op *opening) {
	g.Kind, g.Name = model.GapObject, key.name
	g.Group, g.Resource, g.Namespace = key.stream.Group, key.stream.Resource, key.stream.Namespace
	g.Start, g.End = op.period.start, op.period.end
	e.gap(g)
}

// ripen hands over the events whose write the watch must have delivered by now.
func (e *Engine) ripen(s *stream, visit map[*group]struct{}) {
	var kept []*event
	for _, in := range s.waiting {
		if !e.ripe(s, in) {
			kept = append(kept, in)
			continue
		}
		if in.group != nil {
			visit[in.group] = struct{}{}
			continue
		}
		e.orphaned(s, in)
	}
	s.waiting = kept
	old := e.horizon().Add(-e.margin())
	expired := func(in *event) bool { return in.Stage.Before(old) }
	e.keys -= count(s.nameless, expired) + count(s.bulk, expired)
	s.nameless = slices.DeleteFunc(s.nameless, expired)
	s.bulk = slices.DeleteFunc(s.bulk, expired)
}

func count(events []*event, match func(*event) bool) int {
	n := none
	for _, in := range events {
		if match(in) {
			n++
		}
	}
	return n
}

func (e *Engine) ripe(s *stream, in *event) bool {
	if len(s.feeds) == none {
		return e.now.Sub(in.Stage) > e.opts.Lag+e.opts.Stale
	}
	return e.passed(s, noText, in.Stage)
}

// orphaned judges a create whose event has no object name. With a UID it is exact, so a write must exist for it.
func (e *Engine) orphaned(s *stream, in *event) {
	if in.taken != nil {
		return
	}
	if in.uid == noText || in.failed() || in.flagged {
		e.unmatched++
		return
	}
	if !s.covers(in) || s.lists(in.uid) || e.overload.holds(in.Stage) {
		return
	}
	v := model.Verdict{Outcome: model.OutcomeWatchGap, Basis: model.BasisUID, Author: in.User, Via: in.Via, Audit: in.ID}
	v.Row, v.File, v.Notes = rowAudit+in.ID, in.Input == model.InputFile, s.notes(in)
	e.out = append(e.out, model.Entry{Type: model.EntryVerdict, Verdict: &v})
}

func (s *stream) lists(uid string) bool {
	for _, t := range s.tips {
		if t.UID == uid {
			return true
		}
	}
	return slices.ContainsFunc(s.opens, func(op *opening) bool {
		return slices.ContainsFunc(slices.Collect(maps.Values(op.objects)), func(o releases.Object) bool { return o.UID == uid })
	})
}

// covers is false for what happened before the first list, or after the last producer stopped watching.
func (s *stream) covers(in *event) bool {
	if s.first.IsZero() || !in.Received.After(s.first) {
		return false
	}
	for _, f := range s.feeds {
		if !f.closed || f.through.After(in.Received) {
			return true
		}
	}
	return false
}

func (s *stream) notes(in *event) []string {
	inside := func(p period) bool { return p.holds(in.Stage) || p.holds(in.Received) }
	if slices.ContainsFunc(s.gaps, inside) ||
		slices.ContainsFunc(s.opens, func(op *opening) bool { return op.complete && inside(op.period) }) {
		return []string{model.NoteUnwatched}
	}
	return nil
}

func (p period) holds(at time.Time) bool {
	return !p.end.IsZero() && !at.Before(p.start) && !at.After(p.end)
}
