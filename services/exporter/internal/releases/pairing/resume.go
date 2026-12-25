package pairing

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
)

// Resume is taken after a Tick, once its entries are stored. head is the newest entry of the ledger then.
func (e *Engine) Resume(head uint64) *Resume {
	e.last = head
	r := &Resume{
		Floor: e.last + one, Seq: e.last, Held: e.oldest(), First: e.first, Position: e.position, Heard: e.heard, Marked: e.marked,
		Silent: e.silent, Overload: Span{Start: e.overload.start, End: e.overload.end}, Outside: e.leftOut(),
	}
	if r.Held.IsZero() {
		r.Held = e.now
	}
	since := e.OpenSince()
	maps.DeleteFunc(e.lows, func(hourSec int64, _ uint64) bool { return time.Unix(hourSec, none).Before(since) })
	for _, seq := range e.lows {
		r.Floor = min(r.Floor, seq)
	}
	r.Producers, r.Opens = e.positions(), e.unresolved()
	return r
}

// OpenSince is the start of the oldest hour a restart has to pair again: what the ledger does not hold must be kept from there.
func (e *Engine) OpenSince() time.Time {
	if e.heard.IsZero() {
		return e.heard
	}
	// A slow producer may tell a write again as long as it is remembered.
	since := earliest(e.oldest(), e.heard.Add(-hour*(retainHours+one)))
	for key := range e.counts {
		since = earliest(since, time.Unix(key.hour, none))
	}
	return since.Add(-e.margin()).Truncate(hour).UTC()
}

// oldest is the time of the oldest thing not let go of.
func (e *Engine) oldest() time.Time {
	var oldest time.Time
	for _, g := range e.groups {
		for _, w := range g.writes {
			oldest = earliest(oldest, w.at)
		}
		for _, in := range g.events {
			oldest = earliest(oldest, in.Received)
		}
	}
	for _, s := range e.streams {
		for _, in := range slices.Concat(s.nameless, s.bulk) {
			oldest = earliest(oldest, in.Received)
		}
		for _, op := range s.opens {
			oldest = earliest(oldest, op.at)
		}
	}
	return oldest
}

func earliest(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (e *Engine) positions() []Position {
	through := map[string][]releases.StreamPos{}
	for key, s := range e.streams {
		for name, f := range s.feeds {
			through[name] = append(through[name], releases.StreamPos{
				Group: key.Group, Resource: key.Resource, Namespace: key.Namespace, Through: f.through,
			})
		}
	}
	out := make([]Position, none, len(e.producers))
	for _, name := range slices.Sorted(maps.Keys(e.producers)) {
		p := e.producers[name]
		out = append(out, Position{Producer: name, Seq: p.seq, At: p.at, Through: through[name]})
	}
	return out
}

func (e *Engine) unresolved() []Open {
	var out []Open
	for key, s := range e.streams {
		for _, op := range s.opens {
			if op.complete {
				out = append(out, Open{
					Producer: op.producer, Group: key.Group, Resource: key.Resource, Namespace: key.Namespace,
					Span: Span{Start: op.period.start, End: op.period.end},
				})
			}
		}
	}
	slices.SortFunc(out, func(a, b Open) int {
		return cmp.Or(a.Span.End.Compare(b.Span.End), cmp.Compare(a.Producer, b.Producer))
	})
	return out
}
