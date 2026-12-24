package keys

import (
	"fmt"
	"slices"
	"time"
)

// unknown asks for one check per new key: from then on a period stands for it.
func (k *Keeper) unknown(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return id != noText && k.value.State == noText && k.hash.State == noText && id != k.refused &&
		!slices.Contains(k.held, id) && k.met(id) < none
}

// met finds the period that covers the values of a key the exporter does not have.
func (k *Keeper) met(id string) int {
	return slices.IndexFunc(k.periods, func(p Period) bool {
		return p.Key == KeyValue && p.FoundID == id && (p.Unsure || p.End.IsZero())
	})
}

// allowSeal is about the key a value was sealed with. One the exporter does not know can be a rotation it is behind with, so
// the value is stored.
func (k *Keeper) allowSeal(id string, at time.Time) error {
	if slices.Contains(k.held, id) {
		k.sealed, k.refused = first(k.sealed, at), noText
		return nil
	}
	k.sealed = time.Time{}
	if id == k.refused {
		return k.blame(&k.seal, k.sealing().fromRecord(id), at)
	}
	k.doubt(id, at)
	return nil
}

func (k *Keeper) doubt(id string, at time.Time) {
	i := k.met(id)
	switch {
	case i < none:
		k.periods = append(k.periods, Period{
			ID: KeyValue + idMark + time.Now().UTC().Format(time.RFC3339Nano), Key: KeyValue, State: StateStale, FoundID: id,
			Start: at, Exact: true, Unsure: true,
		})
	case !k.periods[i].End.IsZero() || at.Before(k.periods[i].Start):
		k.periods[i].Start, k.periods[i].End = first(at, k.periods[i].Start), time.Time{}
	default:
		return
	}
	k.unsaved = true
	k.savePeriods()
}

// judge decides on the keys records named, and returns when a problem with them ended.
func (k *Keeper) judge(now time.Time) time.Time {
	if k.value.State == StateDifferent {
		k.refused = k.value.FoundID
		k.confirm(func(p *Period) bool { return p.FoundID == k.refused })
	}
	if k.value.State != noText {
		return now
	}
	all := len(k.periods)
	k.periods = slices.DeleteFunc(k.periods, func(p Period) bool { return p.Unsure && slices.Contains(k.held, p.FoundID) })
	k.unsaved = k.unsaved || len(k.periods) != all
	for i := range k.periods {
		if p := &k.periods[i]; p.Unsure && p.End.IsZero() && !k.sealed.IsZero() {
			p.End, k.unsaved = later(p.Start, k.sealed), true
		}
	}
	k.confirm(func(p *Period) bool { return now.Sub(p.Start) >= strangeFor })
	switch {
	case k.seal.State == noText:
	case !k.sealed.IsZero():
		k.seal = Problem{}
		return k.sealed
	case slices.Contains(k.held, k.seal.FoundID):
		k.seal = Problem{}
	}
	return now
}

// confirm turns the unsure periods of a key that is a problem into real ones. One inside another period waits for its end.
func (k *Keeper) confirm(problem func(*Period) bool) {
	for i := range k.periods {
		p := &k.periods[i]
		if !p.Unsure || !problem(p) {
			continue
		}
		if at := k.open(KeyValue); at >= none && p.End.IsZero() {
			if !p.Start.Before(k.periods[at].Start) {
				continue
			}
			p.End = k.periods[at].Start
		}
		p.Unsure, k.unsaved = false, true
		right := k.sealing()
		if !p.End.IsZero() {
			lg.Warn(fmt.Sprintf(logSealed, p.Start.Format(timeFormat), p.End.Format(timeFormat), p.Key, p.FoundID, right.place(), right.KnownID))
		} else if k.value.State == noText {
			k.seal = right.fromRecord(p.FoundID)
		}
	}
}

// cover moves the start of what stops the values back to a record that waited in the stream.
func (k *Keeper) cover(key string, at time.Time) bool {
	i := k.open(key)
	if i < none || !at.Before(k.periods[i].Start) {
		return false
	}
	k.periods[i].Start, k.unsaved = at, true
	return true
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
