package pairing

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

const (
	kindUpdate kind = iota
	kindCreate
	kindDelete
	kindBulk
)

// Fresh reports whether a record was not taken yet: a sender repeats what it is not sure was stored.
func (e *Engine) Fresh(rec *releases.Record) bool {
	p, ok := e.producers[rec.Producer]
	if !ok {
		return true
	}
	_, stored := p.ahead[rec.Seq]
	return rec.Seq > p.seq && !stored
}

// Told reports whether another producer already delivered this write the same way.
func (e *Engine) Told(rec *releases.Record) bool {
	w := e.find(rec)
	return w != nil && slices.ContainsFunc(w.links, func(l link) bool { return l.previous == rec.Write.Previous })
}

func (e *Engine) find(rec *releases.Record) *write {
	g, ok := e.groups[objectKey{stream: keyOf(rec), name: rec.Write.Name}]
	if !ok {
		return nil
	}
	for _, w := range slices.Backward(g.writes) {
		if w.uid == rec.Write.UID && w.version == rec.Write.Version {
			return w
		}
	}
	return nil
}

// Record takes one record of the watch side. seq is its ledger entry, zero for one the chain does not hold.
func (e *Engine) Record(rec *releases.Record, seq uint64) {
	e.note(rec.At)
	e.last = max(e.last, seq)
	e.follow(rec)
	e.watch(rec, seq)
}

// note keeps the lowest entry that can hold something of an hour: what comes in from now on has a higher one.
func (e *Engine) note(at time.Time) {
	if hourSec := at.Truncate(hour).Unix(); e.lows[hourSec] == none {
		e.lows[hourSec] = e.last + one
	}
}

func (e *Engine) watch(rec *releases.Record, seq uint64) {
	switch rec.Kind {
	case releases.KindScope:
		e.rescope(rec.Scope)
	case releases.KindOpen:
		e.open(rec, seq)
	case releases.KindClose:
		e.closeFeed(rec)
	case releases.KindProgress:
		for _, at := range rec.Through {
			e.advance(streamKey{Group: at.Group, Resource: at.Resource, Namespace: at.Namespace}, rec.Producer, at.Through)
		}
	case releases.KindWrite:
		if rec.Write != nil {
			e.write(rec, seq)
		}
	default:
		// The other kinds tell nothing of a write.
	}
}

func (e *Engine) follow(rec *releases.Record) {
	p := e.producer(rec.Producer)
	for _, seq := range slices.Sorted(maps.Keys(p.ahead)) {
		if seq < rec.Seq {
			e.step(p, p.ahead[seq])
			delete(p.ahead, seq)
		}
	}
	e.step(p, rec)
	e.stepAhead(p)
}

// stepAhead goes on through the records already stored: a Resume that left one out would make it a lost one.
func (e *Engine) stepAhead(p *producer) {
	for rec := p.ahead[p.seq+one]; rec != nil; rec = p.ahead[p.seq+one] {
		delete(p.ahead, rec.Seq)
		e.step(p, rec)
	}
}

func (e *Engine) producer(name string) *producer {
	p, ok := e.producers[name]
	if !ok {
		p = &producer{ahead: map[uint64]*releases.Record{}}
		e.producers[name] = p
	}
	return p
}

func (e *Engine) step(p *producer, rec *releases.Record) {
	if lost := rec.Seq - p.seq - one; rec.Seq > p.seq+one {
		g := &model.Gap{Kind: model.GapSequence, Producer: rec.Producer, Start: p.at, End: rec.At, Lost: lost}
		if rec.Kind == releases.KindLoss {
			g.Start = rec.Since
		}
		p.lose(period{start: g.Start, end: g.End})
		e.gap(g)
	}
	p.seq, p.at = max(p.seq, rec.Seq), rec.At
	if rec.At.After(e.delivered) {
		e.delivered = rec.At
	}
}

// lose joins the oldest periods once there are too many: that can keep a gap, never cancel one.
func (p *producer) lose(missing period) {
	p.broken = append(p.broken, missing)
	if len(p.broken) > maxBroken {
		p.broken[one].start = p.broken[none].start
		p.broken = p.broken[one:]
	}
}

func (e *Engine) rescope(scope *releases.Scope) {
	if scope == nil {
		return
	}
	clear(e.scope)
	clear(e.excluded)
	for _, r := range scope.Resources {
		e.scope[r] = struct{}{}
	}
	for _, ns := range scope.Excluded {
		e.excluded[ns] = struct{}{}
	}
}

// InScope is false for everything until discovery said what it watches: nothing could be paired before.
func (e *Engine) InScope(ev *model.Event) bool {
	_, watched := e.scope[schema.GroupResource{Group: ev.Group, Resource: ev.Resource}.String()]
	return watched && !e.Excluded(ev.Namespace)
}

// Excluded is false for every namespace until discovery said which ones it leaves out.
func (e *Engine) Excluded(namespace string) bool {
	_, excluded := e.excluded[namespace]
	return excluded
}

func (e *Engine) write(rec *releases.Record, seq uint64) {
	key := keyOf(rec)
	e.advance(key, rec.Producer, rec.At)
	if w := e.find(rec); w != nil {
		if !e.Told(rec) {
			w.links = append(w.links, linkOf(rec.Write))
			e.schedule(e.groups[objectKey{stream: key, name: rec.Write.Name}], time.Time{})
		}
		return
	}
	if e.remembers(rec) {
		return
	}
	g := e.group(objectKey{stream: key, name: rec.Write.Name})
	e.order++
	in := rec.Write
	delete(e.stream(key).unwatched, in.UID+rowVersion+in.Version)
	if in.Event == releases.EventAdded {
		delete(e.stream(key).unwatched, in.UID)
	}
	w := &write{
		at: rec.At, seq: seq, order: e.order, uid: in.UID, version: in.Version, event: in.Event,
		links: []link{linkOf(in)}, marked: !in.DeletedAt.IsZero(), terminating: in.Terminating, deleteStart: in.DeleteStart, past: e.earlier,
	}
	if seq == none {
		w.record = rec
		if !e.loading {
			e.recount(g.key, w)
		}
	}
	e.move(key, in, rec.At)
	if e.full(rec.At, rec.At) {
		g.learn(w.uid, w.version, rec.At)
		e.emit(row{id: w.row(), write: w, verdict: model.Verdict{Outcome: model.OutcomeOverload}}, g)
		e.schedule(g, rec.At)
		return
	}
	e.keys++
	g.writes = append(g.writes, w)
	for i := len(g.writes) - one; i > none && g.writes[i].at.Before(g.writes[i-one].at); i-- {
		g.writes[i], g.writes[i-one] = g.writes[i-one], g.writes[i]
	}
	e.schedule(g, rec.At)
}

func (e *Engine) full(from, to time.Time) bool {
	if e.keys < e.opts.MaxKeys || e.loading || e.opts.Replay {
		return false
	}
	from = from.Add(-e.opts.Skew)
	// The period only grows while a write inside it can still be judged.
	if e.overload.start.IsZero() || e.overload.end.Before(e.horizon()) || from.Before(e.overload.start) {
		e.overload.start = from
	}
	if to.After(e.overload.end) {
		e.overload.end = to
	}
	return true
}

func (e *Engine) move(key streamKey, in *releases.Write, at time.Time) {
	s := e.stream(key)
	g := e.groups[objectKey{stream: key, name: in.Name}]
	// A slower producer tells of a version after another one told of what followed it.
	older := func(t tip) bool { return g != nil && t.UID == in.UID && g.descends(t.UID, t.Version, in.Version) }
	gone := in.Event != releases.EventDeleted && s.deleted(in.Name, in.UID)
	if t, _ := s.asOf(in.Name, at); !gone && !older(t.tip) {
		s.moved(in, at)
	}
	for _, op := range slices.SortedStableFunc(slices.Values(s.opens), func(a, b *opening) int { return a.period.end.Compare(b.period.end) }) {
		if !older(op.before[in.Name]) && !s.listedSince(in.Name, at, op) && (!gone || op.objects[in.Name].UID == in.UID) {
			s.precedes(op, in, at)
		}
	}
}

// precedes takes a write into what was known before a list that is not compared yet.
func (s *stream) precedes(op *opening, in *releases.Write, at time.Time) {
	o, listed := op.objects[in.Name]
	earlier := !at.After(op.period.end)
	if in.Event == releases.EventDeleted {
		// A deletion explains why the list lacks the object, also when the other producer saw it a moment later.
		if earlier || o.UID != in.UID {
			shift(op.before, in, at)
		}
		return
	}
	if !earlier {
		return
	}
	shift(op.before, in, at)
	if !listed {
		s.shows(in.Name, state{tip: tip{UID: in.UID, At: op.period.end}, gone: true, list: op})
	}
}

func shift(tips map[string]tip, in *releases.Write, at time.Time) {
	if t, ok := tips[in.Name]; ok && t.At.After(at) {
		return
	}
	if in.Event == releases.EventDeleted {
		// Another object of the same name may have gone unseen, which this deletion says nothing of.
		if tips[in.Name].UID == in.UID {
			delete(tips, in.Name)
		}
		return
	}
	next := tip{UID: in.UID, Version: in.Version, Terminating: !in.DeletedAt.IsZero(), At: at}
	if old := tips[in.Name]; old.UID == in.UID {
		next.Requester = old.Requester
	}
	tips[in.Name] = next
}

func linkOf(in *releases.Write) link {
	l := link{previous: in.Previous, statusOnly: in.StatusOnly, versionOnly: in.VersionOnly, skipped: in.Skipped}
	for _, m := range in.Managers {
		if m.Bumped {
			l.bumped++
			l.manager = m
		}
	}
	return l
}

func (w *write) row() string { return w.uid + rowVersion + w.version }

// Late reports an event of writes no longer held: it needs a replay. Its entry is the verdict that amends, so it gets no own one.
func (e *Engine) Late(ev *model.Event) bool {
	return !e.opts.Replay && !e.loading && !ev.Stage.After(e.horizon().Add(e.margin()))
}

// EventID tells events apart. The client may choose the audit ID, so it alone does not make two events one.
func EventID(ev *model.Event) string {
	name := ev.Name
	// It comes from the answer, which one of two inputs may have cut off.
	if ev.Generated {
		name = noText
	}
	return digest(ev.ID, ev.User, ev.Via, ev.Verb, ev.Group, ev.Resource, ev.Subresource, ev.Namespace, name, stamp(ev.Received), stamp(ev.Stage))
}

// Held reports an event taken before: an input sends one again when it is not sure it was stored.
func (e *Engine) Held(ev *model.Event) bool {
	_, held := e.ids[EventID(ev)]
	return held
}

// Event takes an audit event, unless it comes too late.
func (e *Engine) Event(ev *model.Event, stored bool) bool {
	if ev.Input != model.InputFile {
		e.hear(ev.Stage)
	}
	if e.Late(ev) {
		return false
	}
	if e.Held(ev) {
		return true
	}
	e.note(ev.Received)
	s := e.stream(streamKey{Group: ev.Group, Resource: ev.Resource, Namespace: ev.Namespace})
	if e.full(ev.Received, ev.Stage) {
		return true
	}
	e.ids[EventID(ev)] = ev.Stage
	e.identify(ev)
	if ev.Verb != model.VerbCollection {
		e.place(s, e.classify(ev, stored))
		return true
	}
	if len(ev.Items) == none {
		in := e.classify(ev, stored)
		s.bulk = append(s.bulk, in)
		e.keys++
		return true
	}
	for i := range ev.Items {
		in := e.classify(ev, stored)
		in.uid = ev.Items[i].UID
		in.item = &ev.Items[i]
		e.attach(s, in, ev.Items[i].Name)
	}
	return true
}

func (e *Engine) place(s *stream, in *event) {
	if in.Name != noText {
		e.attach(s, in, in.Name)
		return
	}
	e.keys++
	s.nameless = append(s.nameless, in)
}

func (e *Engine) attach(s *stream, in *event, name string) {
	g := e.group(objectKey{stream: streamKey{Group: in.Group, Resource: in.Resource, Namespace: in.Namespace}, name: name})
	in.group = g
	e.keys++
	g.events = append(g.events, in)
	s.waiting = append(s.waiting, in)
	if len(g.issued) > none {
		e.schedule(g, time.Time{})
	}
}

func (e *Engine) hear(at time.Time) {
	if e.first.IsZero() || at.Before(e.first) {
		e.first = at
	}
	if e.silent && at.After(e.position) {
		e.gap(&model.Gap{Kind: model.GapInput, Start: e.position, End: at})
		e.silent = false
	}
	if at.After(e.position) {
		e.position = at
	}
}

func (e *Engine) classify(ev *model.Event, stored bool) *event {
	e.order++
	in := &event{Event: ev, order: e.order, stored: stored, past: e.earlier, kind: kindOf(ev)}
	if p := ev.Policy; p != nil {
		creates := in.kind == kindCreate
		in.flagged = p.Retried || (p.Old == model.OldNone) != creates
	}
	in.uid = uidOf(ev, in.flagged)
	in.noop = noop(in)
	return in
}

func kindOf(ev *model.Event) kind {
	switch {
	case ev.Verb == model.VerbCreate || ev.Code == http.StatusCreated:
		return kindCreate
	case ev.Verb == model.VerbDelete:
		return kindDelete
	case ev.Verb == model.VerbCollection:
		return kindBulk
	default:
		return kindUpdate
	}
}

func uidOf(ev *model.Event, flagged bool) string {
	if ev.UID != noText {
		return ev.UID
	}
	if ev.Policy != nil && (!flagged || ev.Policy.Old != model.OldNone && ev.Code != http.StatusCreated) {
		return ev.Policy.UID
	}
	return ev.ObjectUID
}

// A request that finishes a deletion answers with the version before it, so it only looks like one that changed nothing.
func noop(in *event) bool {
	if in.kind != kindUpdate || in.Gone {
		return false
	}
	if in.Policy != nil && !in.flagged && (in.Policy.Same || in.Version != noText && in.Policy.Old == in.Version) {
		return true
	}
	return in.Verb == model.VerbUpdate && in.pinned() && in.ObjectVersion == in.Version
}

// pinned reports a request that named the version it replaces, which the API server then held it to.
func (in *event) pinned() bool {
	return in.Verb == model.VerbUpdate && in.ObjectVersion != noText && in.ObjectVersion != noVersion
}

func (in *event) failed() bool { return in.Code >= http.StatusInternalServerError }

// fits reports whether the version is one the request's attempts can have seen.
func (in *event) fits(version string) bool {
	v, err := strconv.ParseUint(version, decimal, uintBits)
	if err != nil || in.Policy == nil {
		return false
	}
	for _, set := range in.Policy.Digits {
		if set != none && set&(one<<(v%digitBase)) == none {
			return false
		}
		v /= digitBase
	}
	return true
}
