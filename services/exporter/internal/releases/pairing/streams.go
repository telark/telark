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
	// While loading, a write made after the next list may come before it: it does not go on with a watch that ended.
	if f, ok := e.stream(key).feeds[producer]; ok && !f.closed && through.After(f.through) {
		f.through = through
	}
}

func (e *Engine) closeFeed(rec *releases.Record) {
	if f, ok := e.stream(keyOf(rec)).feeds[rec.Producer]; ok {
		f.closed, f.through = true, rec.At
	}
}

func (e *Engine) open(rec *releases.Record, seq uint64) {
	key := keyOf(rec)
	s := e.stream(key)
	op := s.opening(rec, seq)
	for _, o := range rec.Objects {
		op.objects[o.Name] = o
	}
	if !rec.Last {
		return
	}
	// A restart between two parts has seen the first one, but compared nothing yet.
	op.complete, op.kind, op.seq = true, gapKinds[rec.Reason], seq
	op.period = period{start: s.before(rec), end: rec.At}
	if s.first.IsZero() {
		s.first = rec.At
		if rec.Reason == releases.OpenNamespace {
			s.first = rec.Since
		}
	}
	if f, ok := s.feeds[rec.Producer]; ok {
		// The producer knows when its old watch ended. While loading, a write it made after this list may have come before it.
		if !f.closed && !rec.Since.IsZero() {
			f.through = rec.Since
		}
		s.past[rec.Producer] = append(s.past[rec.Producer], *f)
	}
	s.feeds[rec.Producer] = &feed{opened: rec.At, through: rec.At}
	s.outrun(op)
	s.knownAt(op)
	e.listed(key, s, op)
	s.precede(op)
	for name, o := range op.objects {
		if g, ok := e.groups[objectKey{stream: key, name: name}]; ok {
			g.learn(o.UID, o.Version, rec.At)
		}
	}
}

// precede has the initial list compared after all, with one made before it that came in only now.
func (s *stream) precede(op *opening) {
	next := s.initial
	if next != nil && !op.period.end.Before(next.period.end) {
		return
	}
	s.initial = nil
	if op.period.start.IsZero() {
		s.initial = op
	}
	if next == nil {
		return
	}
	next.preceded = true
	if slices.Contains(s.opens, next) {
		return
	}
	next.before = map[string]tip{}
	for name, o := range op.objects {
		next.before[name] = tip{UID: o.UID, Version: o.Version, Terminating: o.Terminating, At: op.period.end}
	}
	s.opens = append(s.opens, next)
}

// listed takes what a list shows that was not known, and that objects are gone.
func (e *Engine) listed(key streamKey, s *stream, op *opening) {
	for name, o := range op.objects {
		t := op.before[name]
		if e.accounts(objectKey{stream: key, name: name}, t, o) {
			continue
		}
		now := tip{UID: o.UID, Version: o.Version, Terminating: o.Terminating, At: op.period.end}
		if s.told(name, op.period.end) {
			op.before[name] = now
		}
		s.shows(name, state{tip: now, list: op})
	}
	for name, t := range maps.Clone(op.before) {
		if _, shown := op.objects[name]; shown || t.At.After(op.period.end) {
			continue
		}
		if s.told(name, op.period.end) {
			delete(op.before, name)
		}
		s.shows(name, state{tip: tip{UID: t.UID, At: op.period.end}, gone: true, list: op})
	}
}

func (s *stream) opening(rec *releases.Record, seq uint64) *opening {
	for _, op := range s.opens {
		if op.producer == rec.Producer && !op.complete {
			// Every part of a list has the time of that list. Another time is a new list, and the rest of the old one got lost.
			if !op.at.Equal(rec.At) {
				op.at = rec.At
				clear(op.objects)
			}
			return op
		}
	}
	op := &opening{producer: rec.Producer, seq: seq, at: rec.At, objects: map[string]releases.Object{}, told: map[string]struct{}{}}
	s.opens = append(s.opens, op)
	return op
}

// before is when the watch was last known to work. It stays zero for the first list ever: nothing was missed then.
func (s *stream) before(rec *releases.Record) time.Time {
	if rec.Reason != releases.OpenStart {
		return rec.Since
	}
	last := s.lastWatched(rec.Producer, period{end: rec.At})
	if last.IsZero() && s.first.Before(rec.At) {
		return s.first
	}
	return last
}

func (e *Engine) settle(key streamKey, s *stream) {
	var kept []*opening
	for _, op := range s.opens {
		// Its own producer still has to tell what happened right after the list, which another clock may put before it.
		if op.complete && (e.passed(s, op.period.end) && !e.catchingUp(s, op) || e.abandoned(s)) {
			e.resolve(key, s, op)
			continue
		}
		// The rest of this list will not come anymore, and waiting for it would hold everything since.
		if !op.complete && e.delivered.Sub(e.producer(op.producer).at) > retainHours*hour {
			continue
		}
		kept = append(kept, op)
	}
	s.opens = kept
}

// passed reports whether every live producer has told all it saw up to at. One far behind the newest record has
// stopped, and says nothing: while no other came that far, what it may have seen is still open.
func (e *Engine) passed(s *stream, at time.Time) bool {
	// The rest of a list may still come, and then what its producer saw since.
	if slices.ContainsFunc(s.opens, func(op *opening) bool {
		return !op.complete && !op.at.After(at) && e.delivered.Sub(e.producer(op.producer).at) <= e.opts.Stale
	}) {
		return false
	}
	need := at.Add(e.opts.Lag)
	told, stopped := false, false
	for _, f := range s.feeds {
		switch {
		case f.closed && f.through.Before(at):
		case f.closed, !f.through.Before(need):
			told = true
		case e.delivered.Sub(f.through) <= e.opts.Stale:
			return false
		default:
			stopped = true
		}
	}
	return told || !stopped
}

// catchingUp reports whether a producer whose first list came in late still sends what it saw up to this one, however far behind.
func (e *Engine) catchingUp(s *stream, op *opening) bool {
	need := op.period.end.Add(e.opts.Lag)
	for name, f := range s.feeds {
		if p := e.producers[name]; op.preceded && !f.closed && f.through.Before(need) && p != nil && e.now.Sub(p.heard) <= e.opts.Stale {
			return true
		}
	}
	return false
}

// abandoned reports that nothing came in for long of any producer of the stream. Nothing newer may ever say that they stopped, and
// what their last lists show has to be told all the same.
func (e *Engine) abandoned(s *stream) bool {
	live := func(name string) bool {
		p := e.producers[name]
		return p != nil && e.now.Sub(p.heard) <= e.opts.Stale
	}
	for name, f := range s.feeds {
		if !f.closed && live(name) {
			return false
		}
	}
	return !slices.ContainsFunc(s.opens, func(op *opening) bool { return !op.complete && live(op.producer) })
}

func (e *Engine) resolve(key streamKey, s *stream, op *opening) {
	if op.kind == model.GapRestart {
		s.restarted(op)
	}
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
		e.compare(objectKey{stream: key, name: name}, op, compare)
	}
	for _, name := range slices.Sorted(maps.Keys(op.before)) {
		t := op.before[name]
		if _, listed := op.objects[name]; listed || t.At.After(op.period.end) || s.shownSince(name, t.UID, op.period.end) {
			continue
		}
		e.vanished(objectKey{stream: key, name: name}, t, op.period, compare)
		if compare {
			op.told[name] = struct{}{}
		}
	}
}

// restarted looks again for the start: how far the others had come by the list depends on what had arrived then, which an exporter
// started since does not know.
func (s *stream) restarted(op *opening) {
	if last := s.lastWatched(op.producer, period{end: op.period.end}); !last.IsZero() {
		op.period.start = earliest(last, op.period.end)
	}
}

// lastWatched is when another producer last watched before the end of a period. One that came back before the end and went on
// has a gap of its own for the time until then.
func (s *stream) lastWatched(but string, p period) time.Time {
	for name, f := range s.feeds {
		if name == but {
			continue
		}
		for _, watch := range append(slices.Clone(s.past[name]), *f) {
			switch {
			case !watch.opened.Before(p.end):
				// It came back later, and says nothing of this period.
			case watch.through.Before(p.end):
				p.start = latest(p.start, watch.through)
			default:
				p.start = latest(p.start, watch.opened)
			}
		}
	}
	return p.start
}

// watched reports whether another producer followed the stream through the whole period, with no record of it missing.
func (e *Engine) watched(s *stream, op *opening) bool {
	for name, f := range s.feeds {
		if p := e.producers[name]; name == op.producer || p == nil || slices.ContainsFunc(p.broken, op.period.overlaps) {
			continue
		}
		spans := func(watch feed) bool { return op.period.within(watch, e.opts.Skew) }
		if spans(*f) || slices.ContainsFunc(s.past[name], spans) {
			return true
		}
	}
	return false
}

func (p period) overlaps(other period) bool {
	return !other.end.Before(p.start) && other.start.Before(p.end)
}

// within asks for a little more than the period itself, as the two clocks may differ. A period can also start with the feed.
func (p period) within(f feed, skew time.Duration) bool {
	return (f.opened.Equal(p.start) || !f.opened.After(p.start.Add(-skew))) && !f.through.Before(p.end.Add(skew))
}

// accounts reports whether the list shows nothing of an object the watch had not delivered.
func (e *Engine) accounts(key objectKey, t tip, o releases.Object) bool {
	return t.UID == o.UID && t.Version == o.Version || e.knows(key, o.UID, o.Version)
}

func (e *Engine) compare(key objectKey, op *opening, tell bool) {
	o, t := op.objects[key.name], op.before[key.name]
	if e.accounts(key, t, o) {
		return
	}
	if t.At.After(op.period.end) && t.UID == o.UID {
		return
	}
	if t.UID != noText && t.UID != o.UID && !e.stream(key.stream).shownSince(key.name, t.UID, op.period.end) {
		e.vanished(key, t, op.period, tell)
	}
	if tell {
		g := &model.Gap{UID: o.UID, To: o.Version}
		s := e.stream(key.stream)
		s.unwatched[o.UID+rowVersion+o.Version] = op.period
		if t.UID == o.UID {
			g.From = t.Version
		} else {
			s.unwatched[o.UID] = op.period
		}
		e.unwatched(key, g, op.period)
		op.told[key.name] = struct{}{}
		if known, ok := e.groups[key]; ok {
			e.schedule(known, time.Time{})
		}
	}
}

// knows looks for a delivered write: what the list itself taught does not count.
func (e *Engine) knows(key objectKey, uid, version string) bool {
	g, ok := e.groups[key]
	return ok && slices.ContainsFunc(g.writes, func(w *write) bool { return w.uid == uid && w.version == version })
}

// overtaken tells of the objects only a slow producer had seen: the list that no longer shows them was compared before.
func (e *Engine) overtaken(key streamKey, s *stream) {
	for _, name := range slices.Sorted(maps.Keys(s.unsure)) {
		known := s.states[name]
		delete(s.unsure, name)
		for i := range max(len(known)-one, none) {
			was, next := known[i], known[i+one]
			switch {
			case !s.lost(known, i), next.list != nil && next.list.kind == model.GapNamespace:
			case !e.passed(s, next.At) && !e.abandoned(s):
				s.unsure[name] = earliest(s.unsure[name], next.At)
			default:
				e.vanished(objectKey{stream: key, name: name}, was.tip, period{start: was.At, end: next.At}, true)
			}
		}
	}
}

func (e *Engine) vanished(key objectKey, t tip, p period, tell bool) {
	g := e.group(key)
	g.learn(t.UID, t.Version, p.end)
	g.held = latest(g.held, p.end)
	e.schedule(g, p.end)
	if tell {
		e.stream(key.stream).vanished[t.UID] = p.end
		e.unwatched(key, &model.Gap{UID: t.UID, From: t.Version}, p)
	}
}

func (e *Engine) unwatched(key objectKey, g *model.Gap, p period) {
	g.Kind, g.Name = model.GapObject, key.name
	g.Group, g.Resource, g.Namespace = key.stream.Group, key.stream.Resource, key.stream.Namespace
	g.Start, g.End = p.start, p.end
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
		visit[in.group] = struct{}{}
	}
	s.waiting = kept
}

// expire lets go of what no write still judged can need. It runs after every write due was judged.
func (e *Engine) expire(s *stream) {
	horizon := e.horizon()
	if len(s.opens) == none {
		for name, old := range s.past {
			s.past[name] = slices.DeleteFunc(old, func(f feed) bool { return f.through.Before(horizon.Add(-e.opts.Keep)) })
		}
	}
	expired := func(in *event) bool {
		return in.Stage.Before(horizon.Add(-e.margin())) && e.ripe(s, in) && !s.listing(func(o releases.Object) bool { return o.UID == in.uid })
	}
	for _, in := range s.nameless {
		if expired(in) {
			e.orphaned(s, in)
		}
	}
	e.keys -= count(s.nameless, expired) + count(s.bulk, expired)
	s.nameless = slices.DeleteFunc(s.nameless, expired)
	s.bulk = slices.DeleteFunc(s.bulk, expired)
	s.outdated(horizon.Add(-e.opts.Keep), e.margin())
	if s.initial != nil && !horizon.IsZero() && s.initial.period.end.Before(e.heard.Add(-hour*(retainHours+one))) {
		s.initial = nil
	}
	old := func(p period) bool { return p.end.Before(horizon.Add(-e.opts.Keep)) }
	s.gaps = slices.DeleteFunc(s.gaps, old)
	maps.DeleteFunc(s.unwatched, func(_ string, p period) bool { return old(p) })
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
	if e.opts.Replay {
		return true
	}
	if len(s.feeds) == none {
		return e.delivered.Sub(in.Stage) > e.opts.Lag+e.opts.Stale
	}
	return e.passed(s, in.Stage)
}

// orphaned judges a create whose event has no object name. With a UID it is exact, so a write must exist for it.
func (e *Engine) orphaned(s *stream, in *event) {
	if in.taken != nil || in.past || e.loaded[in.row()] != nil {
		return
	}
	if in.uid == noText || in.failed() || in.flagged {
		e.unmatched++
		return
	}
	if !s.covers(in) || s.lists(in.uid) && !s.missed(in.uid, in) || e.overload.holds(in.Stage) {
		return
	}
	v := model.Verdict{Outcome: model.OutcomeWatchGap, Basis: model.BasisUID, Author: in.User, Via: in.Via, Audit: in.ID}
	v.Row, v.File, v.Notes = in.row(), in.Input == model.InputFile, s.notes(in)
	e.out = append(e.out, model.Entry{Type: model.EntryVerdict, Verdict: &v})
}

func (s *stream) lists(uid string) bool {
	for _, t := range s.tips {
		if t.UID == uid {
			return true
		}
	}
	return false
}

// listing reports whether a list not compared yet shows an object.
func (s *stream) listing(match func(releases.Object) bool) bool {
	return slices.ContainsFunc(s.opens, func(op *opening) bool {
		return slices.ContainsFunc(slices.Collect(maps.Values(op.objects)), match)
	})
}

// missed reports whether only the list after a gap showed what an event of that gap made.
func (s *stream) missed(id string, in *event) bool {
	p, only := s.unwatched[id]
	return only && p.during(in)
}

func (p period) during(in *event) bool { return p.holds(in.Stage) || p.holds(in.Received) }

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
	inside := func(p period) bool { return p.during(in) }
	if slices.ContainsFunc(s.gaps, inside) ||
		slices.ContainsFunc(s.opens, func(op *opening) bool { return op.complete && inside(op.period) }) {
		return []string{model.NoteUnwatched}
	}
	return nil
}

func (p period) holds(at time.Time) bool {
	return !p.end.IsZero() && !at.Before(p.start) && !at.After(p.end)
}
