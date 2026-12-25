package pairing

import (
	"maps"
	"slices"
	"strconv"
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

// follows reports the newer of two versions of a name, which tell their order where two clocks do not.
func follows(version, older string) bool {
	next, err := strconv.ParseUint(version, decimal, uintBits)
	last, lastErr := strconv.ParseUint(older, decimal, uintBits)
	return err == nil && lastErr == nil && last < next
}

// following is the time of a write, but never before that of an older version nor after that of a newer one.
func (s *stream) following(in *releases.Write, at time.Time) time.Time {
	for _, known := range s.states[in.Name] {
		if follows(in.Version, known.Version) {
			at = latest(at, known.At)
		}
	}
	for _, known := range s.states[in.Name] {
		if follows(known.Version, in.Version) && !known.At.IsZero() && !at.Before(known.At) {
			at = known.At.Add(-time.Nanosecond)
		}
	}
	return at
}

// outrun puts what followed the versions of a list after it, where the clock of the list was ahead, and what came before them not
// after it, where that clock was behind.
func (s *stream) outrun(op *opening) {
	for name, o := range op.objects {
		known, older := s.states[name], none
		for i, k := range known {
			if follows(o.Version, k.Version) {
				older = i + one
			}
		}
		for i := range known[:older] {
			if known[i].At.After(op.period.end) {
				known[i].At = op.period.end
			}
		}
		if first := slices.IndexFunc(known, func(k state) bool { return follows(k.Version, o.Version) }); first >= none {
			for i := range known[first:] {
				known[first+i].At = latest(known[first+i].At, op.period.end.Add(time.Nanosecond))
			}
		}
		if len(known) > none {
			s.crown(name)
		}
	}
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
	s.unsure[name] = earliest(s.unsure[name], now.At)
	s.crown(name)
}

func (s *stream) crown(name string) {
	known := s.states[name]
	if newest := known[len(known)-one]; newest.gone {
		delete(s.tips, name)
	} else {
		s.tips[name] = newest.tip
	}
}

// early reports whether a write its producer tells after a list seems to come before that list: the clock of another producer, or
// its own at the list, was a little off. What a producer tells after its list always happened after it.
func (s *stream) early(rec *releases.Record) bool {
	return s.misplaced(rec) >= none
}

func (s *stream) misplaced(rec *releases.Record) int {
	in, f := rec.Write, s.feeds[rec.Producer]
	if f == nil || !rec.At.After(f.opened) {
		return -one
	}
	gone := in.Event == releases.EventDeleted
	return slices.IndexFunc(s.states[in.Name], func(known state) bool {
		return !known.At.IsZero() && !known.At.After(f.opened) && known.UID == in.UID && known.gone == gone && (gone || known.Version == in.Version)
	})
}

// putBack takes away the state such a write left too early, and looks again at what was known before the list.
func (s *stream) putBack(rec *releases.Record) {
	name := rec.Write.Name
	if at := s.misplaced(rec); at > none {
		s.states[name] = slices.Delete(s.states[name], at, at+one)
		s.crown(name)
	}
	if rec.Write.Event == releases.EventDeleted {
		delete(s.ended, rec.Write.UID)
	}
	for _, op := range s.opens {
		if op.producer == rec.Producer && op.complete && !s.told(name, op.period.end) {
			s.recall(op, name)
		}
	}
}

// recall is what was known of an object when a list was made, not counting that list, less what a producer saw go right after it.
func (s *stream) recall(op *opening, name string) {
	known := s.states[name][none]
	for _, next := range s.states[name][one:] {
		if next.list != op && !next.At.After(op.period.end) {
			known = next
		}
	}
	if o, listed := op.objects[name]; known.gone || s.deleted(known.UID) && (!listed || o.UID != known.UID) {
		delete(op.before, name)
	} else {
		op.before[name] = known.tip
	}
}

func (s *stream) moved(in *releases.Write, at time.Time) {
	if in.Event != releases.EventDeleted {
		s.learn(in.Name, state{tip: tip{UID: in.UID, Version: in.Version, Terminating: !in.DeletedAt.IsZero(), At: at}})
		return
	}
	for _, op := range s.opens {
		op.explain(in)
	}
	s.ended[in.UID] = at
	if t := s.tips[in.Name]; t.UID == in.UID {
		at = latest(at, t.At)
	}
	// Another object of the same name may have gone unseen, which this deletion says nothing of.
	if then, _ := s.asOf(in.Name, at); !then.gone && then.UID == in.UID {
		s.learn(in.Name, state{tip: tip{UID: in.UID, Version: in.Version, At: at}, gone: true})
	}
}

// deleted reports whether a producer saw the object go. It never comes back: a slower one's write of it is never the newest state.
func (s *stream) deleted(uid string) bool {
	_, ended := s.ended[uid]
	return ended
}

// lost reports whether the object of one state is not in any later one, and nothing told of that yet.
func (s *stream) lost(known []state, at int) bool {
	was := known[at]
	_, told := s.vanished[was.UID]
	return !was.gone && !told && !s.deleted(was.UID) && !was.At.Before(s.first) &&
		!slices.ContainsFunc(known[at+one:], func(later state) bool { return !later.gone && later.UID == was.UID })
}

// shownSince reports an object still there after a list that lacks it: the clock of that list was ahead of its creation.
func (s *stream) shownSince(name, uid string, at time.Time) bool {
	return slices.ContainsFunc(s.states[name], func(known state) bool { return !known.gone && known.UID == uid && known.At.After(at) })
}

func (s *stream) knownAt(op *opening) {
	op.before = maps.Clone(s.tips)
	for name := range s.states {
		s.recall(op, name)
	}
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
	s.learn(name, now)
	for _, op := range slices.SortedStableFunc(slices.Values(s.opens), inTime) {
		_, listed := op.objects[name]
		if op == now.list || !op.complete || !op.period.end.After(now.At) || s.changedSince(name, now.At, op) || !listed && s.deleted(now.UID) {
			continue
		}
		if now.gone {
			delete(op.before, name)
			continue
		}
		op.before[name] = now.tip
		if !listed {
			s.shows(name, state{tip: tip{UID: now.UID, At: op.period.end}, gone: true, list: op})
		}
	}
}

func inTime(a, b *opening) int { return a.period.end.Compare(b.period.end) }

// outdated lets go of the states before a time, but for the last of them and those not looked through yet.
func (s *stream) outdated(before time.Time, margin time.Duration) {
	for _, at := range s.unsure {
		before = earliest(before, at.Add(-margin))
	}
	old := func(_ string, at time.Time) bool { return at.Before(before) }
	maps.DeleteFunc(s.ended, old)
	maps.DeleteFunc(s.vanished, old)
	for name, known := range s.states {
		_, next := s.asOf(name, before)
		if next == len(known) && !known[next-one].At.After(before) {
			delete(s.states, name)
			continue
		}
		s.states[name] = slices.Delete(known, none, next-one)
	}
}

// forget lets go of what only the time around a restart needs.
func (s *stream) forget() {
	clear(s.states)
	clear(s.ended)
	clear(s.unsure)
}
