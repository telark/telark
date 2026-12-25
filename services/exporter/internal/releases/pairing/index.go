package pairing

import (
	"maps"
	"slices"

	"github.com/telark/telark/internal/releases"
)

// Usable is false for the index of another version.
func (x *Index) Usable() bool { return x.Format == indexFormat }

// Index is what the entries loaded so far say, up to seq and its hash. Each has to be older than any an engine still needs.
func (l *Loader) Index(seq uint64, hash string) *Index {
	e := l.engine
	for _, s := range e.streams {
		for _, f := range s.feeds {
			e.delivered = latest(e.delivered, f.through)
		}
	}
	e.forget()
	x := &Index{Format: indexFormat, Seq: seq, Hash: hash, Starts: l.starts, Broken: map[string][]Span{}, Sessions: e.sessions}
	if len(e.scope) > none {
		x.Scope = &releases.Scope{Resources: slices.Sorted(maps.Keys(e.scope)), Excluded: slices.Sorted(maps.Keys(e.excluded))}
	}
	for key, s := range e.streams {
		feeds := map[string]indexFeed{}
		for name, f := range s.feeds {
			feeds[name] = indexFeed{Opened: f.opened, Through: f.through, Closed: f.closed}
		}
		x.Streams = append(x.Streams, indexStream{
			Group: key.Group, Resource: key.Resource, Namespace: key.Namespace, First: s.first, Tips: s.tips, Feeds: feeds,
		})
	}
	for name, p := range e.producers {
		for _, lost := range p.broken {
			x.Broken[name] = append(x.Broken[name], Span{Start: lost.start, End: lost.end})
		}
	}
	return x
}

func (l *Loader) adopt(x *Index) {
	e := l.engine
	e.rescope(x.Scope)
	maps.Copy(l.starts, x.Starts)
	maps.Copy(e.sessions, x.Sessions)
	for _, stored := range x.Streams {
		s := e.stream(streamKey{Group: stored.Group, Resource: stored.Resource, Namespace: stored.Namespace})
		s.first = stored.First
		maps.Copy(s.tips, stored.Tips)
		for name, f := range stored.Feeds {
			s.feeds[name] = &feed{opened: f.Opened, through: f.Through, closed: f.Closed}
		}
	}
	for name, lost := range x.Broken {
		for _, span := range lost {
			e.producer(name).lose(period{start: span.Start, end: span.End})
		}
	}
}
