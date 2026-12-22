package ledger

import (
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (l *Ledger) Prune(now time.Time) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ready(); err != nil {
		return none, err
	}
	if err := l.clear(); err != nil {
		return none, err
	}
	count := none
	for reason := l.pruneReason(now); reason != noReason; reason = l.pruneReason(now) {
		if err := l.pruneOldest(now, reason); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (l *Ledger) pruneReason(now time.Time) string {
	switch {
	case len(l.sealed) == none:
		return noReason
	case l.opts.Retention > none && now.Sub(l.sealed[oldest].meta.To) > l.opts.Retention:
		return model.PruneAge
	case l.over(none):
		return model.PruneDisk
	default:
		return noReason
	}
}

func (l *Ledger) over(need int64) bool {
	if l.opts.MaxBytes <= none {
		return false
	}
	used := l.stored() + need
	if l.opts.Extra != nil {
		used += l.opts.Extra()
	}
	return used > l.opts.MaxBytes-reserveBytes
}

func (l *Ledger) makeRoom(now time.Time, need int64) error {
	if !l.over(need) {
		return nil
	}
	if err := l.clear(); err != nil {
		return err
	}
	for l.over(need) {
		var err error
		switch {
		case len(l.sealed) > none:
			err = l.pruneOldest(now, model.PruneDisk)
		case l.worthSealing(now):
			err = l.seal()
		default:
			err = ErrFull
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// A new segment starts with the prune entry of the last one: sealing it for that alone would never end.
func (l *Ledger) worthSealing(now time.Time) bool {
	count := l.open.meta.Count
	return count > one || count == one && dayOf(now).After(l.open.name.day)
}

// The prune entry skips the size check: the reserve is there for it, and without it nothing could be freed.
func (l *Ledger) pruneOldest(now time.Time, reason string) error {
	old := l.sealed[oldest].meta
	b, err := encode(l.head, now, []model.Entry{{Type: model.EntryPrune, Prune: &model.Prune{
		Reason: reason, FirstSeq: old.First, LastSeq: old.Last, LastHash: old.Hash, From: old.From, To: old.To,
	}}})
	if err != nil {
		return err
	}
	// No rotation while a segment is open: compressing it needs more room than a full disk has.
	if l.file == nil || l.sealing {
		if err := l.rotate(now, int64(len(b.data))); err != nil {
			return err
		}
	}
	if err := l.store(b); err != nil {
		return err
	}
	l.pruned = old.Last
	l.dropDue = true
	return l.clear()
}

func (l *Ledger) clear() error {
	if err := l.sweep(); err != nil {
		return err
	}
	if !l.dropDue || l.opts.Drop == nil {
		return nil
	}
	if err := l.opts.Drop(l.oldest()); err != nil {
		return err
	}
	l.dropDue = false
	return nil
}

// After a clock set back, a later segment can hold the earliest time.
func (l *Ledger) oldest() time.Time {
	from := l.open.meta.From
	for _, s := range l.sealed {
		if from.IsZero() || s.meta.From.Before(from) {
			from = s.meta.From
		}
	}
	return from
}

// The manifest goes last: alone, it still says which pruned segment it belonged to.
func (l *Ledger) sweep() error {
	for len(l.sealed) > none && l.sealed[oldest].meta.Last <= l.pruned {
		l.layout++
		for _, ext := range []string{extGzip, extManifest} {
			if err := durable.Remove(l.path(l.sealed[oldest].name, ext)); err != nil {
				return err
			}
		}
		l.sealed = l.sealed[one:]
	}
	return nil
}
