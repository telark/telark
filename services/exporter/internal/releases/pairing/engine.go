package pairing

import (
	"container/heap"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func New(opts Options, now time.Time) *Engine {
	return &Engine{
		opts: opts, started: now, now: now,
		scope: map[string]struct{}{}, excluded: map[string]struct{}{},
		producers: map[string]*producer{}, streams: map[streamKey]*stream{}, groups: map[objectKey]*group{},
		counts: map[countKey]*model.Count{}, recounts: map[countSlot]int{}, judged: map[int64]map[string]struct{}{},
		loaded: map[string]*model.Verdict{}, gapsSeen: map[string]time.Time{}, lows: map[int64]uint64{}, ids: map[string]time.Time{},
		audits: map[string]time.Time{}, sessions: map[string][]session{},
	}
}

func Defaults(live bool) Options {
	return Options{
		Live: live, Wait: DefaultWait, Silence: DefaultSilence, Lag: DefaultLag, Skew: DefaultSkew,
		Keep: DefaultKeep, Stale: DefaultStale, MaxKeys: DefaultMaxKeys,
	}
}

// Tick returns the entries that became certain by now.
func (e *Engine) Tick(now time.Time) []model.Entry {
	if now.After(e.now) {
		e.now = now
	}
	// A sender whose clock is ahead must not hide that the input stopped.
	if e.position.After(e.now) {
		e.position = e.now
	}
	if e.delivered.After(e.now) {
		e.delivered = e.now
	}
	for _, p := range e.producers {
		if p.heard.IsZero() {
			p.heard = e.now
		}
	}
	e.heard = e.progress()
	mark := e.mark()
	e.marked = mark
	visit := map[*group]struct{}{}
	for key, s := range e.streams {
		e.settle(key, s)
		e.overtaken(key, s)
		e.ripen(s, visit)
	}
	e.due.drain(mark, visit)
	e.kept.drain(e.heard, visit)
	for _, g := range inOrder(visit) {
		// An emptied group may still be queued after a new one took its key.
		if e.groups[g.key] == g {
			e.evaluate(g, mark)
		}
	}
	for _, s := range e.streams {
		e.expire(s)
	}
	e.closeHours(e.heard)
	e.leaveOutside()
	e.forget()
	return e.take()
}

func (e *Engine) take() []model.Entry {
	out := e.out
	e.out = nil
	return out
}

// progress is the time up to which every audit event had its chance to arrive.
func (e *Engine) progress() time.Time {
	switch {
	case e.opts.Replay:
		return e.now
	case !e.opts.Live:
		return e.now.Add(-e.opts.Lag)
	}
	// After a restart the API server may still be sending again what it could not deliver meanwhile.
	if e.starting() || e.position.IsZero() {
		return e.heard
	}
	return e.position.Add(-e.opts.Wait)
}

func (e *Engine) starting() bool {
	return !e.opts.Replay && e.now.Before(e.started.Add(e.opts.Wait))
}

// mark is the time up to which writes get a verdict. Past heard the input is silent, which proves nothing.
func (e *Engine) mark() time.Time {
	if !e.opts.Live || e.opts.Replay {
		return e.heard
	}
	if e.starting() {
		return e.marked
	}
	if quiet := e.now.Add(-e.opts.Wait - e.opts.Silence); quiet.After(e.heard) {
		return quiet
	}
	return e.heard
}

// horizon is the time before which verdicts are no longer revised in memory, only through a replay.
func (e *Engine) horizon() time.Time {
	if e.heard.IsZero() || e.opts.Replay {
		return time.Time{}
	}
	return e.heard.Add(-e.opts.Keep)
}

func (e *Engine) margin() time.Duration { return e.opts.Lag + e.opts.Lag }

// Position is the time of the newest event a live input delivered.
func (e *Engine) Position() time.Time { return e.position }

func (e *Engine) Unmatched() int { return e.unmatched }

func (e *Engine) schedule(g *group, at time.Time) {
	heap.Push(&e.due, due{at: at, group: g})
}

func (e *Engine) stream(key streamKey) *stream {
	s, ok := e.streams[key]
	if !ok {
		s = &stream{
			tips: map[string]tip{}, states: map[string][]state{}, feeds: map[string]*feed{}, past: map[string][]feed{},
			unwatched: map[string]period{}, ended: map[string]time.Time{}, vanished: map[string]time.Time{}, unsure: map[string]time.Time{},
		}
		e.streams[key] = s
	}
	return s
}

func (e *Engine) group(key objectKey) *group {
	g, ok := e.groups[key]
	if ok {
		return g
	}
	g = &group{key: key, base: map[string]*known{}, issued: map[string]string{}, lost: map[string]struct{}{}}
	// A late write may replace an older version than the newest one.
	for _, known := range e.stream(key.stream).states[key.name] {
		if !known.gone {
			g.learn(known.UID, known.Version, known.At)
		}
	}
	if t, held := e.stream(key.stream).tips[key.name]; held {
		k := g.learn(t.UID, t.Version, time.Time{})
		k.ending, k.requester = t.Terminating, t.Requester
	}
	e.groups[key] = g
	return g
}

func (g *group) learn(uid, version string, at time.Time) *known {
	k, ok := g.base[uid]
	if !ok {
		k = &known{versions: map[string]time.Time{}}
		g.base[uid] = k
	}
	if version != noText {
		k.versions[version] = at
	}
	return k
}

func (e *Engine) gap(g *model.Gap) {
	id := gapID(g)
	if _, told := e.gapsSeen[id]; told {
		return
	}
	e.gapsSeen[id] = g.End
	e.out = append(e.out, model.Entry{Type: model.EntryGap, Gap: g})
}

func gapID(g *model.Gap) string {
	// Which of the events came last depends on the order they are read in, so an audit ID is told of once.
	if g.Kind == model.GapDuplicate {
		return g.Kind + slash + g.Audit
	}
	return g.Kind + slash + g.Producer + slash + g.Group + slash + g.Resource + slash + g.Namespace + slash + g.UID +
		slash + g.From + slash + g.To + slash + g.Start.UTC().Format(time.RFC3339Nano) + slash + g.End.UTC().Format(time.RFC3339Nano)
}

func keyOf(rec *releases.Record) streamKey {
	return streamKey{Group: rec.Group, Resource: rec.Resource, Namespace: rec.Namespace}
}
