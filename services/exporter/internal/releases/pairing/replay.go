package pairing

import (
	"math"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// NewReplay loads what the ledger holds of the objects some late events name, around the time of these events.
func NewReplay(opts Options, now time.Time, journal Journal, late []*model.Event) *Loader {
	opts.Replay = true
	l := NewLoader(opts, now, nil, &Resume{Seq: math.MaxUint64}, journal)
	l.engine.earlier = false
	l.replay = &window{objects: map[objectKey]struct{}{}, streams: map[streamKey]bool{}, uids: map[string]struct{}{}, audits: map[string]struct{}{}}
	for _, ev := range late {
		l.replay.widen(ev)
	}
	around := opts.Keep + l.engine.margin()
	l.replay.span.start, l.replay.span.end = l.replay.span.start.Add(-around), l.replay.span.end.Add(around)
	return l
}

// Amend pairs the late events with what was loaded, and returns only what they change. An entry holds the event it is based on.
func (l *Loader) Amend(late []*model.Event, now time.Time) []model.Entry {
	e := l.Engine()
	margin := e.margin()
	for _, c := range l.counts {
		if g, ok := e.groups[objectKey{stream: streamKey{Group: c.Group, Resource: c.Resource, Namespace: c.Namespace}, name: c.Name}]; ok {
			g.counted = append(g.counted, period{start: c.From.Add(-margin), end: c.To.Add(margin)})
		}
	}
	// The first Tick tells what holds without the late events, so the second one shows what they add.
	e.Tick(now)
	e.late = late
	for _, ev := range late {
		e.Event(ev, false)
	}
	e.reconsider()
	return e.Tick(now)
}

func streamOf(ev *model.Event) streamKey {
	return streamKey{Group: ev.Group, Resource: ev.Resource, Namespace: ev.Namespace}
}

func (w *window) widen(ev *model.Event) {
	key := streamOf(ev)
	w.audits[ev.ID] = struct{}{}
	w.span.start, w.span.end = earliest(w.span.start, ev.Received), latest(w.span.end, ev.Stage)
	w.streams[key] = w.streams[key] || ev.Name == noText && len(ev.Items) == none
	if ev.Name != noText {
		w.objects[objectKey{stream: key, name: ev.Name}] = struct{}{}
	}
	for _, item := range ev.Items {
		w.objects[objectKey{stream: key, name: item.Name}] = struct{}{}
	}
}

func (w *window) names(key streamKey, name string) bool {
	_, named := w.objects[objectKey{stream: key, name: name}]
	return named || w.streams[key]
}

func (w *window) shows(key streamKey, name string, at time.Time) bool {
	return w.names(key, name) && w.span.holds(at)
}

func (w *window) holds(ev *model.Event) bool {
	key := streamOf(ev)
	if _, watched := w.streams[key]; !watched || !w.span.holds(ev.Received) {
		return false
	}
	return ev.Name == noText || w.names(key, ev.Name)
}

func (l *Loader) replayed(entry *model.Entry) {
	if rec := entry.Record; rec != nil {
		l.replayRecord(rec, entry)
	}
	if entry.Event != nil {
		l.event(entry.Event, true)
	}
	if v := entry.Verdict; v != nil {
		l.replayVerdict(v)
	}
	if g := entry.Gap; g != nil {
		_, watched := l.replay.streams[streamKey{Group: g.Group, Resource: g.Resource, Namespace: g.Namespace}]
		if watched || g.Kind == model.GapDuplicate {
			l.gap(g)
		}
	}
	if c := entry.Count; c != nil && l.replay.names(streamKey{Group: c.Group, Resource: c.Resource, Namespace: c.Namespace}, c.Name) {
		l.counts = append(l.counts, c)
		if !c.To.After(l.replay.span.end) {
			l.lookBack(entry)
		}
	}
}

func (l *Loader) replayRecord(rec *releases.Record, entry *model.Entry) {
	w := l.replay
	if _, watched := w.streams[keyOf(rec)]; !watched {
		return
	}
	switch {
	case rec.At.Before(w.span.start):
		l.fold(entry)
	case !rec.At.After(w.span.end) && (rec.Write == nil || w.names(keyOf(rec), rec.Write.Name)):
		l.begin()
		l.catchUp(rec.At)
		l.engine.watch(rec, entry.Seq)
		if rec.Write != nil {
			w.uids[rec.Write.UID] = struct{}{}
		}
	default:
		// It is of another time or another object.
	}
}

func (l *Loader) replayVerdict(v *model.Verdict) {
	if v.Record != nil {
		l.write(v.Record)
		l.replay.uids[v.Record.Write.UID] = struct{}{}
	}
	if v.Event != nil {
		l.event(v.Event, false)
	}
	uid, _, _ := strings.Cut(v.Row, rowVersion)
	if _, named := l.replay.uids[uid]; named || strings.HasPrefix(v.Row, rowAudit) {
		l.engine.loaded[v.Row] = v
	}
}
