package keys

import (
	"fmt"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
)

// ask says whether to look at the Secrets at once, because they can hold a value key the exporter does not know. Made-up keys
// get no more than one look per interval.
func (k *Keeper) ask(id string, rec *releases.Record) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if id == noText || k.stopped() || !k.sameHash(rec) || k.holds(id) || k.refused(id) || k.met(id) ||
		time.Since(k.asked) < checkInterval {
		return false
	}
	k.asked = time.Now()
	return true
}

func (k *Keeper) stopped() bool { return k.value.State != noText || k.hash.State != noText }

func (k *Keeper) sameHash(rec *releases.Record) bool {
	return rec.HashKeyID != noText && (k.known.Hash == noText || rec.HashKeyID == k.known.Hash)
}

// holds also knows the right key before its Secret was read for the first time.
func (k *Keeper) holds(id string) bool {
	return id != noText && (id == k.known.Value || slices.Contains(k.held, id))
}

// Holds reports whether the exporter can open what the named key sealed.
//
//nolint:revive // The same question as holds, asked from outside the lock.
func (k *Keeper) Holds(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.holds(id)
}

// refused is a key the exporter found in place of the right one.
func (k *Keeper) refused(id string) bool {
	i := k.open(KeyValue)
	return i >= none && k.periods[i].State == StateDifferent && k.periods[i].FoundID == id
}

func (k *Keeper) met(id string) bool {
	return slices.ContainsFunc(k.periods, func(p Period) bool {
		return p.End.IsZero() && slices.ContainsFunc(p.Unknown, func(s Sighting) bool { return s.ID == id })
	})
}

// learn takes the user's own hashing key from the first record that names one: no Secret tells it.
func (k *Keeper) learn(rec *releases.Record, now time.Time) {
	if k.cfg.HashSecret != noText || k.value.State != noText || k.known.Hash != noText || rec.HashKeyID == noText {
		return
	}
	k.hash = Problem{}
	if err := k.save(ids{Value: k.known.Value, Hash: rec.HashKeyID}); err != nil {
		k.hash = k.fingerprint().failed(err)
	}
	k.broken(KeyFingerprint, &k.hash, !k.rights[KeyFingerprint].IsZero(), now)
}

func (k *Keeper) hearHash(rec *releases.Record, now time.Time) bool {
	if k.known.Hash != noText && rec.HashKeyID == k.known.Hash {
		k.right(KeyFingerprint, rec.At, now)
		return true
	}
	// Without a known ID, nothing says that this one is wrong.
	if k.known.Hash != noText || rec.HashKeyID == noText {
		state := k.fingerprint().fromRecord(rec.HashKeyID).State
		k.blame(&Period{Key: KeyFingerprint, State: state, FoundID: rec.HashKeyID, Exact: !k.rights[KeyFingerprint].IsZero()}, rec.At, now)
	}
	return false
}

// hearSeal is about the key a value was sealed with. One the exporter does not know can be a rotation it is behind with, so
// the value is stored. Values that are not stored anyway open no second period.
func (k *Keeper) hearSeal(id string, at, now time.Time, stored bool) bool {
	if k.holds(id) {
		k.right(KeyValue, at, now)
		return true
	}
	if k.known.Value == noText {
		return false
	}
	unknown := id != noText && !k.refused(id)
	if stored || k.open(KeyValue) >= none {
		k.blame(&Period{Key: KeyValue, State: StateStale, FoundID: id, Exact: unknown || k.valueSeen, Unsure: unknown}, at, now)
	}
	return unknown
}

// right can end a period: this record was made after the last wrong one.
func (k *Keeper) right(key string, at, now time.Time) {
	// A clock that is ahead must not end what comes later.
	k.rights[key], k.unsaved = later(k.rights[key], first(at, now)), true
	for i := range k.periods {
		p := &k.periods[i]
		if p.Key == key && p.End.IsZero() && !p.Wrong.IsZero() && !at.Before(p.Wrong) && (p.Right.IsZero() || at.Before(p.Right)) {
			p.Right = at
		}
	}
}

// blame adds a record to the period it belongs to, or starts the given one with it. Records can come late or a second time,
// so a time that a period already has changes nothing.
func (k *Keeper) blame(start *Period, at, now time.Time) {
	if k.past(start.Key, at) {
		return
	}
	i := k.open(start.Key)
	if i < none && start.Unsure {
		i = k.unsure()
	}
	if i < none {
		i = k.next(start.Key, at)
	}
	switch {
	case i < none:
		start.ID, start.Start = k.newID(start.Key, now), first(at, now)
		k.periods = append(k.periods, *start)
		i = len(k.periods) - one
	case !k.periods[i].End.IsZero():
		// The ledger can have the later period already.
		start.ID, start.Start, start.End, start.Unsure = k.newID(start.Key, now), at, k.periods[i].Start, false
		k.periods = append(k.periods, *start)
		i = len(k.periods) - one
	case at.Before(k.periods[i].Start):
		k.periods[i].Start = at
	default:
	}
	k.periods[i].note(start.FoundID, at, k.rights[start.Key])
	k.unsaved = true
}

// past reports a time within a period that ended. The record that ended it is not within.
func (k *Keeper) past(key string, at time.Time) bool {
	return slices.ContainsFunc(k.periods, func(p Period) bool {
		return p.Key == key && !p.End.IsZero() && !at.Before(p.Start) && at.Before(p.End)
	})
}

// next finds the period that ended although this earlier record was still to come.
func (k *Keeper) next(key string, at time.Time) int {
	return slices.IndexFunc(k.periods, func(p Period) bool { return p.Key == key && !p.End.IsZero() && at.Before(p.Start) })
}

// note takes a wrong record. The last right one can be newer and have come first.
func (p *Period) note(id string, at, right time.Time) {
	if p.Key == KeyValue && id != noText {
		p.see(id, at)
	}
	if !at.After(p.Wrong) {
		return
	}
	p.Wrong = at
	if !p.Right.After(at) {
		p.Right = time.Time{}
		if right.After(at) {
			p.Right = right
		}
	}
}

// see remembers a few keys. All others share the last place, which no rotation clears.
func (p *Period) see(id string, at time.Time) {
	i := slices.IndexFunc(p.Unknown, func(s Sighting) bool { return s.ID == id })
	if i < none && len(p.Unknown) >= maxUnknown {
		id, i = noText, slices.IndexFunc(p.Unknown, func(s Sighting) bool { return s.ID == noText })
	}
	if i < none {
		p.Unknown = append(p.Unknown, Sighting{ID: id, At: at})
		return
	}
	p.Unknown[i].At = first(p.Unknown[i].At, at)
}

// decide is about the period of the keys only records named, now that the Secrets were read.
func (k *Keeper) decide(now time.Time) {
	i := k.unsure()
	if i < none {
		return
	}
	p := &k.periods[i]
	if k.unsaved = p.rotated(k.held) || k.unsaved; len(p.Unknown) == none {
		k.periods = slices.Delete(k.periods, i, i+one)
		return
	}
	refused := k.value.State == StateDifferent && k.met(k.value.FoundID)
	if refused || k.value.State == noText && now.Sub(p.Start) >= strangeFor {
		k.confirm(i)
	}
}

// rotated forgets the keys the exporter has by now, and reports whether there was one.
func (p *Period) rotated(held []string) bool {
	all := len(p.Unknown)
	p.Unknown = slices.DeleteFunc(p.Unknown, func(s Sighting) bool { return slices.Contains(held, s.ID) })
	if len(p.Unknown) == all || len(p.Unknown) == none {
		return len(p.Unknown) != all
	}
	p.Start = p.Unknown[none].At
	for _, s := range p.Unknown {
		p.Start = first(p.Start, s.At)
	}
	if slices.Contains(held, p.FoundID) {
		p.FoundID = p.Unknown[none].ID
	}
	return true
}

// confirm turns an unsure period into a real one, or into a part of the one that is open.
func (k *Keeper) confirm(i int) {
	p := &k.periods[i]
	p.Unsure, k.unsaved = false, true
	if !p.Right.IsZero() && !k.wrongs(KeyValue) {
		p.End = p.Right
		right := k.sealing()
		lg.Warn(fmt.Sprintf(logSealed, p.Start.Format(timeFormat), p.End.Format(timeFormat), p.Key, p.FoundID, right.place(), right.KnownID))
		return
	}
	at := slices.IndexFunc(k.periods, func(q Period) bool { return q.ID != p.ID && q.Key == KeyValue && q.End.IsZero() })
	if at < none {
		return
	}
	into := &k.periods[at]
	if p.Start.Before(into.Start) {
		into.Start, into.Exact = p.Start, p.Exact
	}
	if p.Wrong.After(into.Wrong) {
		into.Wrong, into.Right = p.Wrong, p.Right
	}
	into.Unknown = p.Unknown
	k.periods = slices.Delete(k.periods, i, i+one)
}

// cover moves the start of what stops the values back to a record that waited in the stream.
func (k *Keeper) cover(key string, at time.Time) {
	i := k.open(key)
	if i >= none && at.Before(k.periods[i].Start) && !k.past(key, at) {
		k.periods[i].Start, k.unsaved = at, true
	}
}

// first is the earlier time, if both are known.
func first(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
