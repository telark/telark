package keys

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
)

// hear notes which keys a producer has. A stream-open record has no values: it ends a problem or prolongs it, and starts none.
func (k *Keeper) hear(rec *releases.Record, id string, named bool, now time.Time) {
	at := first(rec.At, now)
	if k.facts[rec.Producer] == nil {
		k.facts[rec.Producer] = map[string]Fact{}
	}
	k.heard[rec.Producer] = later(k.heard[rec.Producer], at)
	opened, right := rec.Kind == releases.KindOpen, k.sameHash(rec)
	if named || opened && (right || k.wrongs(KeyFingerprint)) {
		k.tell(rec.Producer, KeyFingerprint, rec.HashKeyID, at)
	}
	if opened && right {
		k.right(KeyFingerprint, rec.At, now)
	}
	// Without the hashing key discovery uses no value key either, so its lack says nothing.
	if named && rec.HashKeyID != noText {
		k.tell(rec.Producer, KeyValue, id, at)
	}
	k.forget(at)
}

func (k *Keeper) tell(producer, key, id string, at time.Time) {
	old := k.facts[producer][key]
	if at.Before(old.At) {
		return
	}
	next := Fact{ID: id, At: at, Doubt: at}
	if !old.At.IsZero() && !k.holds(old.ID) {
		next.Doubt = old.Doubt
	}
	if id == noText || k.value.State == StateDifferent && id == k.value.FoundID {
		next.Doubt = time.Time{}
	}
	k.facts[producer][key], k.unsaved = next, true
}

// wrong compares with the keys of now, so a rotation the exporter was behind with rights itself.
func (k *Keeper) wrong(key string, f Fact) bool {
	switch {
	case f.At.IsZero():
		return false
	case f.ID == noText:
		return true
	case key == KeyFingerprint:
		return k.known.Hash != noText && f.ID != k.known.Hash
	default:
		return f.Doubt.IsZero() && !k.holds(f.ID)
	}
}

func (k *Keeper) wrongs(key string) bool { return !k.told(key).At.IsZero() }

// told is the wrong key discovery told of, with the last record made with it. Of several keys it is always the same one.
func (k *Keeper) told(key string) (last Fact) {
	for _, name := range slices.Sorted(maps.Keys(k.facts)) {
		if f := k.facts[name][key]; k.wrong(key, f) && (last.At.IsZero() || f.ID == last.ID && f.At.After(last.At)) {
			last = f
		}
	}
	return last
}

// judge says which of the value keys only records named are wrong, now that the Secret was read.
func (k *Keeper) judge(now time.Time) {
	for _, facts := range k.facts {
		f, found := facts[KeyValue], k.value.State == StateDifferent
		if !f.Doubt.IsZero() && !k.holds(f.ID) && (found && f.ID == k.value.FoundID || !found && now.Sub(f.Doubt) >= strangeFor) {
			f.Doubt, k.unsaved = time.Time{}, true
			facts[KeyValue] = f
		}
	}
}

// forget drops who is gone. A wrong key counts until all that are left told of theirs: rather too long a problem than none.
func (k *Keeper) forget(now time.Time) {
	for name, facts := range k.facts {
		if !k.gone(name, now) {
			continue
		}
		maps.DeleteFunc(facts, func(key string, f Fact) bool {
			return !k.wrong(key, Fact{ID: f.ID, At: f.At}) || !k.silent(key, now)
		})
		if len(facts) == none || len(k.facts) > maxProducers {
			delete(k.facts, name)
			delete(k.heard, name)
		}
		k.unsaved = true
	}
}

// silent reports a producer that is there and did not tell of this key yet.
func (k *Keeper) silent(key string, now time.Time) bool {
	for name, facts := range k.facts {
		if facts[key].At.IsZero() && !k.gone(name, now) {
			return true
		}
	}
	return false
}

// gone is a producer whose replica started again, or one that is silent while another goes on.
func (k *Keeper) gone(name string, now time.Time) bool {
	replica, start, _ := strings.Cut(name, idMark)
	for other := range k.facts {
		if same, next, _ := strings.Cut(other, idMark); same == replica && next > start {
			return true
		}
	}
	return now.Sub(k.heard[name]) > silentFor
}
