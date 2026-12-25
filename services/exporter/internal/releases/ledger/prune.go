package ledger

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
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
	// Damage is recorded before its segment may go.
	if err := errors.Join(l.tell(now), l.countKept(), l.clear()); err != nil {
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
	case l.opts.Retention > none && now.Sub(l.sealed[oldest].to()) > l.opts.Retention:
		return model.PruneAge
	case l.over(none) && l.spare(now):
		return model.PruneDisk
	default:
		return noReason
	}
}

func (l *Ledger) spare(now time.Time) bool {
	return len(l.sealed) > none && l.belowFloor(&l.sealed[oldest], now)
}

// belowFloor reports whether a segment is older than what a full disk may not cost.
func (l *Ledger) belowFloor(s *segment, now time.Time) bool {
	return l.opts.Floor <= none || now.Sub(s.to()) > l.opts.Floor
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
	if err := errors.Join(l.countKept(), l.clear()); err != nil {
		return err
	}
	for l.over(need) {
		var err error
		switch {
		case l.spare(now):
			err = l.pruneOldest(now, model.PruneDisk)
		case l.worthSealing(now) && (l.belowFloor(&l.open, now) || l.open.size > reserveBytes):
			// Compressing a large segment makes room without costing any history.
			err = l.seal()
		default:
			err = l.full()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Ledger) countKept() error {
	kept, err := durable.Kept(l.dir)
	l.kept = kept
	return err
}

// full names the files set aside, since only a person may delete them.
func (l *Ledger) full() error {
	if len(l.kept) == none {
		return ErrFull
	}
	var total int64
	for _, size := range l.kept {
		total += size
	}
	paths := slices.SortedFunc(maps.Keys(l.kept), func(a, b string) int {
		return cmp.Or(cmp.Compare(l.kept[b], l.kept[a]), cmp.Compare(a, b))
	})
	var named []string
	for _, path := range paths[:min(len(paths), maxNamed)] {
		named = append(named, fmt.Sprintf(keptFormat, path, l.kept[path]))
	}
	return fmt.Errorf(fullFormat, ErrFull, len(paths), total, strings.Join(named, keptSeparator))
}

// lends lets an erase into a full ledger, as long as the reserve keeps enough for the prune and gap entries.
func (l *Ledger) lends(entries []model.Entry, need int64) bool {
	return l.lent+need <= eraseBytes && onlyErases(entries)
}

func onlyErases(entries []model.Entry) bool {
	return !slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Type != model.EntryErase })
}

// refused says why an erase found no room either.
func (l *Ledger) refused(err error, entries []model.Entry, need int64) error {
	if !errors.Is(err, ErrFull) || !onlyErases(entries) {
		return err
	}
	return fmt.Errorf(eraseFormat, err, need, eraseBytes, l.lent)
}

// lend starts again at an entry that needed room: with room, the whole reserve is free.
func lend(lent int64, kind string, size int64) int64 {
	switch kind {
	case model.EntryErase:
		return lent + size
	case model.EntryPrune, model.EntryGap, model.EntryRecovery:
		return lent
	default:
		return none
	}
}

// A new segment starts with the prune entry of the last one: sealing it for that alone would never end.
func (l *Ledger) worthSealing(now time.Time) bool {
	count := l.open.meta.Count
	return count > one || count == one && dayOf(now).After(l.open.name.day)
}

// The prune entry skips the size check: the reserve is there for it, and without it nothing could be freed.
func (l *Ledger) pruneOldest(now time.Time, reason string) error {
	old := &l.sealed[oldest]
	last := old.end()
	erased := Markers{}
	erased.Add(old.meta.Erased...)
	b, err := encode(l.head, now, []model.Entry{{Type: model.EntryPrune, Prune: &model.Prune{
		Reason: reason, FirstSeq: old.meta.First, LastSeq: last.Seq, LastHash: last.Hash, From: old.from(), To: old.to(),
		Damaged: old.damage != nil, Markers: erased.All(),
	}}})
	if err != nil {
		return err
	}
	if err := l.writeFull(b); err != nil {
		return err
	}
	l.pruned = last.Seq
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
	for i := range l.sealed {
		if at := l.sealed[i].from(); from.IsZero() || !at.IsZero() && at.Before(from) {
			from = at
		}
	}
	return from
}

// The manifest goes last: alone, it still says which pruned segment it belonged to.
func (l *Ledger) sweep() error {
	for len(l.sealed) > none && l.sealed[oldest].end().Seq <= l.pruned {
		l.layout++
		old := l.sealed[oldest]
		for _, ext := range []string{extPlain, extGzip, extManifest} {
			if err := l.discard(&old, ext); err != nil {
				return err
			}
		}
		l.sealed = l.sealed[one:]
		if old.damage == nil {
			continue
		}
		if err := l.countKept(); err != nil {
			return err
		}
	}
	return nil
}

// discard keeps a damaged file under another name, outside the chain: only a person may delete it.
func (l *Ledger) discard(s *segment, ext string) error {
	path := l.path(s.name, ext)
	if s.damage != nil {
		if _, err := durable.Keep(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return durable.Remove(path)
}
