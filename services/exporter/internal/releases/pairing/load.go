package pairing

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// NewLoader starts from an index, if there is one, and loads the entries after it. Without a Resume every entry is paired again.
func NewLoader(opts Options, now time.Time, index *Index, from *Resume, journal Journal) *Loader {
	l := &Loader{
		engine: New(opts, now), from: from, journal: journal, floor: max(from.Floor, one),
		starts: map[string]deletion{}, gaps: map[string]struct{}{}, late: map[*model.Count]bool{},
	}
	l.engine.loading, l.engine.earlier = true, true
	if index != nil {
		l.adopt(index)
		l.floor = max(l.floor, index.Seq+one)
	}
	return l
}

func (l *Loader) Load(entry *model.Entry) {
	l.engine.recallSessions(entry)
	switch {
	case l.replay != nil:
		l.replayed(entry)
	case entry.Seq < l.floor:
		l.fold(entry)
	default:
		l.begin()
		if entry.Seq > l.from.Seq {
			l.apply()
		}
		l.intake(entry)
	}
}

// Engine is ready once every entry was loaded.
func (l *Loader) Engine() *Engine {
	l.begin()
	l.take(len(l.journal.Writes))
	l.apply()
	e := l.engine
	for _, p := range e.producers {
		e.stepAhead(p)
	}
	for key, s := range e.streams {
		l.resolved(key, s)
	}
	e.out = slices.DeleteFunc(e.out, func(entry model.Entry) bool {
		_, told := l.gaps[gapID(entry.Gap)]
		return told
	})
	if !l.from.Heard.IsZero() {
		e.final = l.from.Heard.Add(-e.opts.Keep)
	}
	if l.replay == nil {
		l.settle()
		l.countOff()
	}
	e.reconsider()
	e.loading = false
	return e
}

func (e *Engine) reconsider() {
	for _, g := range e.groups {
		e.schedule(g, time.Time{})
	}
}

// begin takes the journal's events. Its writes wait for the entries of their time, but an hour counts from here on.
func (l *Loader) begin() {
	if l.begun {
		return
	}
	l.begun = true
	e := l.engine
	e.last = l.floor - one
	for _, rec := range l.journal.Writes {
		e.note(rec.At)
	}
	for _, ev := range l.journal.Events {
		l.event(ev, false)
	}
}

// catchUp takes the journal's writes up to a time: a list has to be compared with what was known when it was made.
func (l *Loader) catchUp(at time.Time) {
	for len(l.journal.Writes) > none && !l.journal.Writes[none].At.After(at) {
		l.take(one)
	}
}

// judged takes the journal up to a write the next entry judges or counts, with all that came in before it.
func (l *Loader) judged(at time.Time) {
	for i, rec := range slices.Backward(l.journal.Writes) {
		if !rec.At.After(at) {
			l.take(i + one)
			return
		}
	}
}

func (l *Loader) take(n int) {
	for _, rec := range l.journal.Writes[:n] {
		l.write(rec)
	}
	l.journal.Writes = l.journal.Writes[n:]
}

// apply sets what the ledger does not hold. Entries after it were stored in the last moment before the restart.
func (l *Loader) apply() {
	if l.applied {
		return
	}
	l.applied = true
	e, from := l.engine, l.from
	ahead := map[string]map[uint64]*releases.Record{}
	for name, p := range e.producers {
		ahead[name], p.ahead = p.ahead, map[uint64]*releases.Record{}
	}
	for _, at := range from.Producers {
		p := e.producer(at.Producer)
		p.seq, p.at = at.Seq, at.At
		for seq, rec := range ahead[at.Producer] {
			if seq > at.Seq {
				p.ahead[seq] = rec
			}
		}
		e.delivered = latest(e.delivered, at.At)
		for _, pos := range at.Through {
			e.advance(streamKey{Group: pos.Group, Resource: pos.Resource, Namespace: pos.Namespace}, at.Producer, pos.Through)
		}
	}
	for key, s := range e.streams {
		for _, op := range s.opens {
			if o := l.waits(key, op); o != nil {
				op.period.start = o.Span.Start
			}
		}
	}
	e.first, e.position = earliest(e.first, from.First), latest(e.position, from.Position)
	e.heard, e.marked, e.silent = from.Heard, from.Marked, from.Silent
	e.overload = period{start: from.Overload.Start, end: from.Overload.End}
	e.earlier, e.outside = false, from.Outside
}

// waits finds a list the last engine had not compared yet.
func (l *Loader) waits(key streamKey, op *opening) *Open {
	for i, o := range l.from.Opens {
		if o.Producer == op.producer && o.Span.End.Equal(op.period.end) &&
			key == (streamKey{Group: o.Group, Resource: o.Resource, Namespace: o.Namespace}) {
			return &l.from.Opens[i]
		}
	}
	return nil
}

func (l *Loader) intake(entry *model.Entry) {
	e := l.engine
	e.last = entry.Seq - one
	if rec := entry.Record; rec != nil {
		l.catchUp(rec.At)
		e.note(rec.At)
		// The last engine may itself have waited, since a restart, for what was missing before a stored record.
		if p := e.producer(rec.Producer); rec.Seq > p.seq {
			p.ahead[rec.Seq] = rec
		}
		e.watch(rec, entry.Seq)
	}
	if entry.Event != nil {
		l.event(entry.Event, true)
	}
	if v := entry.Verdict; v != nil {
		if v.Record != nil {
			l.judged(v.Record.At)
		}
		e.loaded[v.Row] = v
		if v.Event != nil {
			l.event(v.Event, false)
		}
	}
	if entry.Count != nil {
		l.judged(entry.Count.To)
		l.counts = append(l.counts, entry.Count)
		l.late[entry.Count] = !e.earlier
	}
	l.lookBack(entry)
	e.last = entry.Seq
}

// write takes one the ledger holds no entry of. The last engine had it, whichever entry it comes with here.
func (l *Loader) write(rec *releases.Record) {
	if l.replay != nil && !l.replay.shows(keyOf(rec), rec.Write.Name, rec.At) {
		return
	}
	e, earlier := l.engine, l.engine.earlier
	e.earlier = l.replay == nil
	e.watch(rec, none)
	e.earlier = earlier
}

func (l *Loader) event(ev *model.Event, stored bool) {
	if l.replay == nil || l.replay.holds(ev) {
		l.engine.Event(ev, stored)
	} else if _, reused := l.replay.audits[ev.ID]; reused {
		l.engine.audits[ev.ID] = ev.Stage
	}
}

// fold takes an entry of which only what it says of the objects still counts.
func (l *Loader) fold(entry *model.Entry) {
	e := l.engine
	if rec := entry.Record; rec != nil {
		switch {
		case rec.Kind == releases.KindOpen:
			e.open(rec, entry.Seq)
			s := e.stream(keyOf(rec))
			s.opens = slices.DeleteFunc(s.opens, func(op *opening) bool { return op.complete })
			clear(s.past)
			s.forget()
		case rec.Kind != releases.KindWrite:
			e.watch(rec, entry.Seq)
		case rec.Write != nil:
			e.advance(keyOf(rec), rec.Producer, rec.At)
			e.move(keyOf(rec), rec.Write, rec.At)
			e.stream(keyOf(rec)).forget()
		default:
			// A write record without its write says nothing.
		}
	}
	l.lookBack(entry)
}

// lookBack takes what an entry says of earlier ones, however long ago they were.
func (l *Loader) lookBack(entry *model.Entry) {
	switch {
	case entry.Record != nil && entry.Record.Write != nil:
		l.deletion(entry.Record)
	case entry.Verdict != nil:
		l.asked(entry.Verdict)
	case entry.Gap != nil && entry.Gap.Kind != model.GapContract:
		l.gap(entry.Gap)
	case entry.Count != nil:
		c := entry.Count
		l.touch(objectKey{stream: streamKey{Group: c.Group, Resource: c.Resource, Namespace: c.Namespace}, name: c.Name}, c.UID, c.Last, c.To)
	default:
		// The other entries only repeat what the records say.
	}
}

func (l *Loader) deletion(rec *releases.Record) {
	in := rec.Write
	if in.DeleteStart {
		l.starts[in.UID] = deletion{
			Row: in.UID + rowVersion + in.Version, Group: rec.Group, Resource: rec.Resource, Namespace: rec.Namespace, Name: in.Name,
		}
	}
	if in.Event == releases.EventDeleted {
		delete(l.starts, in.UID)
	}
}

func (l *Loader) asked(v *model.Verdict) {
	if rec := v.Record; rec != nil {
		l.touch(objectKey{stream: keyOf(rec), name: rec.Write.Name}, rec.Write.UID, rec.Write.Version, rec.At)
	}
	uid, _, _ := strings.Cut(v.Row, rowVersion)
	start, ok := l.starts[uid]
	if !ok || start.Row != v.Row {
		return
	}
	key := objectKey{stream: streamKey{Group: start.Group, Resource: start.Resource, Namespace: start.Namespace}, name: start.Name}
	tips := l.engine.stream(key.stream).tips
	if t := tips[key.name]; t.UID == uid {
		t.Requester = v.Author
		tips[key.name] = t
	}
	if g, ok := l.engine.groups[key]; ok {
		g.learn(uid, noText, time.Time{}).requester = v.Author
	}
}

// touch moves an object to a version only a count or a verdict tells of. An object no longer known was deleted since.
func (l *Loader) touch(key objectKey, uid, version string, at time.Time) {
	// What the last engine took after the Resume comes again, and moves the object itself.
	if !l.engine.earlier && l.from.Seq > none && l.replay == nil {
		return
	}
	s := l.engine.stream(key.stream)
	if t := s.tips[key.name]; t.UID == uid && !t.At.After(at) {
		t.Version, t.At = version, at
		s.learn(key.name, state{tip: t})
	}
	if g, ok := l.engine.groups[key]; ok {
		g.learn(uid, version, at)
	}
}

func (l *Loader) gap(g *model.Gap) {
	e := l.engine
	e.gapsSeen[gapID(g)] = g.End
	l.gaps[gapID(g)] = struct{}{}
	told := period{start: g.Start, end: g.End}
	if g.Resource == noText {
		if g.Kind == model.GapSequence {
			e.producer(g.Producer).lose(told)
		}
		return
	}
	s := e.stream(streamKey{Group: g.Group, Resource: g.Resource, Namespace: g.Namespace})
	if g.Kind != model.GapObject {
		s.gaps = append(s.gaps, told)
	} else if g.To == noText {
		s.vanished[g.UID] = g.End
	}
	for _, op := range s.opens {
		if op.complete && op.period.end.Equal(g.End) && (g.Producer == noText || g.Producer == op.producer) {
			// It was compared, so there is nothing left to wait for.
			op.period.start, op.preceded = g.Start, false
			if g.Kind == model.GapObject {
				op.told[g.Name] = struct{}{}
			}
		}
	}
}

// resolved compares again, without a word, the lists the last engine was done with.
func (l *Loader) resolved(key streamKey, s *stream) {
	e := l.engine
	told, gaps, vanished := e.out, s.gaps, maps.Clone(s.vanished)
	// Stored in the last moment, a list can be the first one that another is to be compared with.
	late := slices.DeleteFunc(slices.Clone(s.opens), func(op *opening) bool { return !op.complete || op.seq <= l.from.Seq })
	preceded := func(op *opening) bool {
		return op.period.start.IsZero() && slices.ContainsFunc(late, func(o *opening) bool { return o.period.end.Before(op.period.end) })
	}
	s.opens = slices.DeleteFunc(s.opens, func(op *opening) bool {
		if !op.complete || op.seq > l.from.Seq || l.waits(key, op) != nil || preceded(op) {
			return false
		}
		e.resolve(key, s, op)
		return true
	})
	e.out, s.gaps, s.vanished = told, gaps, vanished
}

// settle hands the stored verdicts to what they judge. The rest stays in loaded, for what may still come.
func (l *Loader) settle() {
	e, held := l.engine, l.from.Held
	byProof, byUID := e.missing()
	for _, g := range e.groups {
		for _, in := range g.events {
			in.past = in.past && in.Received.Before(held)
			for _, v := range byProof[in.ID] {
				if in.proves(v) {
					e.adopt(g, v, in.past)
				}
			}
		}
		for _, w := range g.writes {
			w.past = w.past && w.at.Before(held)
			e.recall(g, w, byUID[w.uid])
		}
	}
	for _, s := range e.streams {
		for _, in := range slices.Concat(s.nameless, s.bulk) {
			in.past = in.past && in.Received.Before(held)
		}
	}
}

// proves is false for the verdict on another event with the same audit ID.
func (in *event) proves(v *model.Verdict) bool {
	uid, _, _ := strings.Cut(v.Row, rowVersion)
	return v.Row == in.row() || uid == in.uid
}

// missing are the stored watch gaps, by the event that proves one, or by object where none does.
func (e *Engine) missing() (byProof, byUID map[string][]*model.Verdict) {
	byProof, byUID = map[string][]*model.Verdict{}, map[string][]*model.Verdict{}
	for id, v := range e.loaded {
		if v.Outcome != model.OutcomeWatchGap {
			continue
		}
		if uid, _, _ := strings.Cut(id, rowVersion); v.Audit == noText {
			byUID[uid] = append(byUID[uid], v)
		} else {
			byProof[v.Audit] = append(byProof[v.Audit], v)
		}
	}
	return byProof, byUID
}

// recall gives a write its stored verdict, and the gap told of the version before it.
func (e *Engine) recall(g *group, w *write, missing []*model.Verdict) {
	if v := e.loaded[w.row()]; v != nil {
		w.stored = v
		e.adopt(g, v, w.past)
	}
	for _, v := range missing {
		if slices.ContainsFunc(w.links, func(l link) bool { return v.Row == w.uid+rowVersion+l.previous }) {
			e.adopt(g, v, w.past)
		}
	}
}

func (e *Engine) adopt(g *group, v *model.Verdict, past bool) {
	if !past {
		g.issued[v.Row] = signOf(v)
	}
	delete(e.loaded, v.Row)
}

// countOff marks the writes a stored count holds: the first ones taken. A count from before the Resume may be of writes the
// journal has let go of; those of a later one are all in the journal, or come again.
func (l *Loader) countOff() {
	left := l.engine.recounts
	for _, c := range l.counts {
		key := objectKey{stream: streamKey{Group: c.Group, Resource: c.Resource, Namespace: c.Namespace}, name: c.Name}
		g, ok := l.engine.groups[key]
		first := func(w *write) bool { return w.record != nil && w.uid == c.UID && w.version == c.First }
		if !l.late[c] && (!ok || !slices.ContainsFunc(g.writes, first)) {
			continue
		}
		left[countSlot{object: key, uid: c.UID, hour: c.From.Truncate(hour).Unix()}] += c.Writes
	}
	for key, g := range l.engine.groups {
		for _, w := range slices.SortedFunc(slices.Values(g.writes), func(a, b *write) int { return cmp.Compare(a.order, b.order) }) {
			l.engine.recount(key, w)
		}
	}
}

func (e *Engine) recount(key objectKey, w *write) {
	slot := countSlot{object: key, uid: w.uid, hour: w.at.Truncate(hour).Unix()}
	if w.record == nil || w.stored != nil || e.loaded[w.row()] != nil || e.recounts[slot] == none {
		return
	}
	w.counted = true
	if e.recounts[slot]--; e.recounts[slot] == none {
		delete(e.recounts, slot)
	}
}
