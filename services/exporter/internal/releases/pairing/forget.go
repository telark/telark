package pairing

import (
	"maps"
	"slices"
	"time"
)

// forget lets go of the producers and streams that are long gone. The last feed of a stream stays, since the gap up to the next
// list starts there.
func (e *Engine) forget() {
	if e.delivered.IsZero() || e.opts.Replay {
		return
	}
	before := e.delivered.Add(-forgetAfter)
	maps.DeleteFunc(e.gapsSeen, func(_ string, end time.Time) bool { return end.Before(before) })
	held := map[streamKey]struct{}{}
	for key := range e.groups {
		held[key.stream] = struct{}{}
	}
	watching := map[string]struct{}{}
	for key, s := range e.streams {
		last := s.forgetFeeds(before)
		if _, busy := held[key]; !busy && s.idle() && e.over(key, last, before) {
			delete(e.streams, key)
			continue
		}
		for name := range s.feeds {
			watching[name] = struct{}{}
		}
	}
	maps.DeleteFunc(e.producers, func(name string, p *producer) bool {
		_, watches := watching[name]
		return !watches && len(p.ahead) == none && p.at.Before(before)
	})
}

// over reports a stream that ended. One of a namespace only left out for now goes on once that is watched again.
func (e *Engine) over(key streamKey, last *feed, before time.Time) bool {
	return last == nil || last.closed && last.through.Before(before) && !e.Excluded(key.Namespace)
}

// forgetFeeds returns the last feed, nil if nobody ever watched.
func (s *stream) forgetFeeds(before time.Time) *feed {
	var last *feed
	for _, f := range s.feeds {
		if last == nil || f.through.After(last.through) {
			last = f
		}
	}
	if len(s.opens) > none {
		return last
	}
	for name, f := range s.feeds {
		if f != last && f.through.Before(before) {
			delete(s.feeds, name)
			delete(s.past, name)
		}
	}
	return last
}

func (s *stream) idle() bool {
	return len(s.opens) == none && len(slices.Concat(s.waiting, s.nameless, s.bulk)) == none && len(s.states) == none
}
