package pairing

import (
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
)

// asOf is what was known of an object at a time, and the place of the first state after it.
func (s *stream) asOf(name string, at time.Time) (then state, next int) {
	known := s.states[name]
	if len(known) == none {
		t, there := s.tips[name]
		return state{tip: t, gone: !there}, one
	}
	next = one
	for next < len(known) && !known[next].At.After(at) {
		next++
	}
	return known[next-one], next
}

// learn puts a state where it belongs in time: records of two producers arrive in any order.
func (s *stream) learn(name string, now state) {
	known := s.states[name]
	t, there := s.tips[name]
	switch {
	case len(known) == none:
		known = []state{{tip: t, gone: !there}}
	case there:
		// The tip alone is told who asked for a deletion.
		known[len(known)-one].tip = t
	default:
		// It is gone, and nothing was added to that.
	}
	s.states[name] = known
	then, next := s.asOf(name, now.At)
	if then.At.After(now.At) {
		return
	}
	if !then.gone && then.UID == now.UID {
		now.Requester = then.Requester
	}
	s.states[name] = slices.Insert(known, next, now)
	if newest := s.states[name][len(known)]; newest.gone {
		delete(s.tips, name)
	} else {
		s.tips[name] = newest.tip
	}
}

func (s *stream) moved(in *releases.Write, at time.Time) {
	if in.Event != releases.EventDeleted {
		s.learn(in.Name, state{tip: tip{UID: in.UID, Version: in.Version, Terminating: !in.DeletedAt.IsZero(), At: at}})
		return
	}
	if t := s.tips[in.Name]; t.UID == in.UID {
		at = latest(at, t.At)
	}
	// Another object of the same name may have gone unseen, which this deletion says nothing of.
	if then, _ := s.asOf(in.Name, at); !then.gone && then.UID == in.UID {
		s.learn(in.Name, state{tip: tip{UID: in.UID, At: at}, gone: true, seen: true})
	}
}

// deleted reports whether a producer saw the object go. It never comes back, so a slower one's write of it says nothing.
func (s *stream) deleted(name, uid string) bool {
	return slices.ContainsFunc(s.states[name], func(known state) bool { return known.seen && known.UID == uid })
}

// knownAt is what was known when a list was made, less what a producer saw go right after it.
func (s *stream) knownAt(op *opening) map[string]tip {
	then := maps.Clone(s.tips)
	for name := range s.states {
		known, _ := s.asOf(name, op.period.end)
		if o, listed := op.objects[name]; known.gone || s.deleted(name, known.UID) && (!listed || o.UID != known.UID) {
			delete(then, name)
		} else {
			then[name] = known.tip
		}
	}
	return then
}

// told reports whether a gap up to the next list was told already: it holds what this one shows.
func (s *stream) told(name string, at time.Time) bool {
	_, next := s.asOf(name, at)
	known := s.states[name]
	if next >= len(known) || known[next].list == nil {
		return false
	}
	_, told := known[next].list.told[name]
	return told
}

// listedSince reports whether another list than this one, but made before it, already showed what followed a time.
func (s *stream) listedSince(name string, at time.Time, op *opening) bool {
	return slices.ContainsFunc(s.states[name], func(known state) bool {
		return known.list != nil && known.list != op && known.At.After(at) && !known.At.After(op.period.end)
	})
}

func (s *stream) changedSince(name string, at time.Time, op *opening) bool {
	return slices.ContainsFunc(s.states[name], func(known state) bool {
		return known.list != op && known.At.After(at) && !known.At.After(op.period.end)
	})
}

// shows takes what a list says of one object. Lists made after it, but here before it, are compared with that.
func (s *stream) shows(name string, now state) {
	for _, op := range s.opens {
		_, listed := op.objects[name]
		if op == now.list || !op.complete || !op.period.end.After(now.At) || s.changedSince(name, now.At, op) || !listed && s.deleted(name, now.UID) {
			continue
		}
		if now.gone {
			delete(op.before, name)
		} else {
			op.before[name] = now.tip
		}
	}
	s.learn(name, now)
}

// outdated lets go of the states before a time, but for the last of them.
func (s *stream) outdated(before time.Time) {
	for name, known := range s.states {
		_, next := s.asOf(name, before)
		if next == len(known) && !known[next-one].At.After(before) {
			delete(s.states, name)
			continue
		}
		s.states[name] = slices.Delete(known, none, next-one)
	}
}
