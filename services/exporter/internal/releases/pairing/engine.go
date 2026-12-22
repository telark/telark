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
		counts: map[countKey]*model.Count{}, counted: map[countKey]struct{}{},
		loaded: map[string]string{}, gapsSeen: map[string]struct{}{},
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
	mark := e.mark()
	visit := map[*group]struct{}{}
	for key, s := range e.streams {
		e.settle(key, s)
		e.ripen(s, visit)
	}
	for len(e.due) > none && !e.due[none].at.After(mark) {
		if next, ok := heap.Pop(&e.due).(due); ok {
			visit[next.group] = struct{}{}
		}
	}
	for _, g := range inOrder(visit) {
		e.evaluate(g, mark)
	}
	e.closeHours(mark)
	return e.take()
}

func (e *Engine) take() []model.Entry {
	out := e.out
	e.out = nil
	return out
}

// mark is the time up to which every audit event had its chance to arrive.
func (e *Engine) mark() time.Time {
	if !e.opts.Live {
		return e.now.Add(-e.opts.Lag)
	}
	// After a restart the API server may still be sending again what it could not deliver meanwhile.
	if !e.opts.Replay && e.now.Before(e.started.Add(e.opts.Wait)) {
		return time.Time{}
	}
	heard := e.position.Add(-e.opts.Wait)
	if quiet := e.now.Add(-e.opts.Wait - e.opts.Silence); quiet.After(heard) {
		return quiet
	}
	return heard
}

// horizon is the time before which verdicts are no longer revised in memory, only through a replay.
func (e *Engine) horizon() time.Time {
	mark := e.mark()
	if mark.IsZero() {
		return mark
	}
	return mark.Add(-e.opts.Keep)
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
		s = &stream{tips: map[string]tip{}, feeds: map[string]*feed{}}
		e.streams[key] = s
	}
	return s
}

func (e *Engine) group(key objectKey) *group {
	g, ok := e.groups[key]
	if ok {
		return g
	}
	g = &group{key: key, base: map[string]*known{}, issued: map[string]string{}}
	if t, held := e.stream(key.stream).tips[key.name]; held {
		g.learn(t.UID, t.Version, time.Time{}).ending = t.Terminating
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
	e.gapsSeen[id] = struct{}{}
	e.out = append(e.out, model.Entry{Type: model.EntryGap, Gap: g})
}

func gapID(g *model.Gap) string {
	return g.Kind + slash + g.Producer + slash + g.Group + slash + g.Resource + slash + g.Namespace + slash + g.UID +
		slash + g.From + slash + g.To + slash + g.Start.UTC().Format(time.RFC3339Nano) + slash + g.End.UTC().Format(time.RFC3339Nano)
}

func keyOf(rec *releases.Record) streamKey {
	return streamKey{Group: rec.Group, Resource: rec.Resource, Namespace: rec.Namespace}
}
