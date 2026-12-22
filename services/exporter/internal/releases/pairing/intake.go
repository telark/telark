package pairing

import (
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
	return !ok || rec.Seq > p.seq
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
	e.follow(rec)
	switch rec.Kind {
	case releases.KindScope:
		e.rescope(rec.Scope)
	case releases.KindOpen:
		e.open(rec)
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
	}
}

func (e *Engine) follow(rec *releases.Record) {
	p, ok := e.producers[rec.Producer]
	if !ok {
		p = &producer{}
		e.producers[rec.Producer] = p
	}
	if lost := rec.Seq - p.seq - one; rec.Seq > p.seq+one && !e.loading && !e.opts.Replay {
		g := &model.Gap{Kind: model.GapSequence, Producer: rec.Producer, Start: p.at, End: rec.At, Lost: lost}
		if rec.Kind == releases.KindLoss {
			g.Start = rec.Since
		}
		p.broken = rec.At
		e.gap(g)
	}
	p.seq, p.at = max(p.seq, rec.Seq), rec.At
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
	_, excluded := e.excluded[ev.Namespace]
	return watched && !excluded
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
	g := e.group(objectKey{stream: key, name: rec.Write.Name})
	e.order++
	in := rec.Write
	w := &write{
		at: rec.At, seq: seq, order: e.order, uid: in.UID, version: in.Version, event: in.Event,
		links: []link{linkOf(in)}, marked: !in.DeletedAt.IsZero(), terminating: in.Terminating, deleteStart: in.DeleteStart,
	}
	if seq == none {
		w.record = rec
	}
	e.move(key, in, rec.At)
	if e.full(rec.At) {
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

func (e *Engine) full(at time.Time) bool {
	if e.keys < e.opts.MaxKeys {
		return false
	}
	if e.overload.start.IsZero() || at.Sub(e.overload.end) > e.opts.Keep {
		e.overload.start = at
	}
	if at.After(e.overload.end) {
		e.overload.end = at
	}
	return true
}

func (e *Engine) move(key streamKey, in *releases.Write, at time.Time) {
	tips := e.stream(key).tips
	if t, ok := tips[in.Name]; ok && t.At.After(at) {
		return
	}
	if in.Event == releases.EventDeleted {
		delete(tips, in.Name)
		return
	}
	tips[in.Name] = tip{UID: in.UID, Version: in.Version, Terminating: !in.DeletedAt.IsZero(), At: at}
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

// Event takes an audit event. One too late for the writes still held is refused: it needs a replay.
func (e *Engine) Event(ev *model.Event, stored bool) bool {
	if ev.Input != model.InputFile {
		e.hear(ev.Stage)
	}
	if !e.opts.Replay && !e.loading && !ev.Stage.After(e.horizon().Add(e.margin())) {
		return false
	}
	s := e.stream(streamKey{Group: ev.Group, Resource: ev.Resource, Namespace: ev.Namespace})
	if e.full(ev.Stage) {
		return true
	}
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
	s.waiting = append(s.waiting, in)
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
	if at.After(e.now) {
		at = e.now
	}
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
	in := &event{Event: ev, order: e.order, stored: stored, kind: kindOf(ev)}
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
