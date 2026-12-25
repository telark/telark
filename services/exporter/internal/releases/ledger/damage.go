package ledger

import (
	"compress/flate"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

var lg = logger.NewCustomLogger(logPrefix)

// Damaged records damage to a file that is not part of the chain, and is kept beside the new one.
func (l *Ledger) Damaged(now time.Time, d model.Damage) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ready(); err != nil {
		return err
	}
	l.damages = append(l.damages, &damage{Damage: d, Next: l.head})
	return errors.Join(l.tell(now), l.countKept())
}

// damaging tells what is wrong with a file from a disk that fails, which another try may still read.
func damaging(err error) bool {
	var corrupt flate.CorruptInputError
	return errors.As(err, &corrupt) || slices.ContainsFunc([]error{
		ErrBroken, fs.ErrNotExist, gzip.ErrHeader, gzip.ErrChecksum, io.ErrUnexpectedEOF, io.EOF,
	}, func(kind error) bool { return errors.Is(err, kind) })
}

// setAside marks a segment that a reader could not read to its end. An error that is no damage comes back as it was.
func (l *Ledger) setAside(s *segment, cause error) error {
	if !damaging(cause) {
		return cause
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ready(); err != nil {
		return err
	}
	now := time.Now()
	i := slices.IndexFunc(l.sealed, func(other segment) bool { return other.name == s.name })
	switch {
	case i >= none && l.sealed[i].damage == s.damage:
		if err := l.setSealedAside(i, cause); err != nil {
			return err
		}
	case i < none && l.file != nil && !l.sealing && l.open.name == s.name:
		found, err := examine(l.tail(), head{}, []head{l.open.meta.start()})
		if err != nil {
			return err
		}
		if err := l.setOpenAside(found, l.head.Seq, now); err != nil {
			return err
		}
	default:
		// Pruned, or set aside by another reader meanwhile.
	}
	return l.tell(now)
}

// A segment set aside before can lose more. One that reads as far as it did has another problem.
func (l *Ledger) setSealedAside(i int, cause error) error {
	old := l.sealed[i]
	found, err := l.examineFiles(old.name, []head{old.meta.start(), l.endBefore(i)})
	if err != nil {
		return err
	}
	if old.damage != nil && found.valid.Count >= old.meta.Count {
		return cause
	}
	l.damages = slices.DeleteFunc(l.damages, func(d *damage) bool { return d == old.damage })
	l.sealed[i] = l.salvage(old.name, found, old.size, &old.meta)
	since := old.meta.From
	if found.valid.Count > none {
		since = found.valid.To
	}
	l.sealed[i].damage.Next = old.end()
	l.sealed[i].damage.span(since, old.to())
	return nil
}

func (l *Ledger) endBefore(i int) head {
	if i == none {
		return head{}
	}
	return l.sealed[i-one].end()
}

// examineFiles prefers the file that reads further, if there are two.
func (l *Ledger) examineFiles(n name, starts []head) (probe, error) {
	best := probe{valid: after(starts[none])}
	for _, ext := range []string{extGzip, extPlain} {
		found, err := l.examineFile(n, ext, starts)
		if err != nil {
			return best, err
		}
		if found.valid.Count > best.valid.Count {
			best, best.plain = found, ext == extPlain
		}
	}
	return best, nil
}

func (l *Ledger) examineFile(n name, ext string, starts []head) (probe, error) {
	r, err := l.openSegment(n, ext)
	if err != nil && damaging(err) {
		return probe{valid: after(starts[none])}, nil
	}
	if err != nil {
		return probe{}, err
	}
	found, err := examine(r, head{}, starts)
	return found, errors.Join(err, r.Close())
}

// salvage keeps what can be read of a segment in the chain, and every marker known to be in it. The files stay as they are.
func (l *Ledger) salvage(n name, found probe, size int64, known *manifest) segment {
	found.valid.inherit(known)
	ext := extGzip
	if found.plain {
		ext = extPlain
	}
	d := &damage{
		Damage: model.Damage{File: filepath.Join(segmentsDir, n.String()+ext)}, Segment: n.String(), Plain: found.plain,
		Valid: found.valid, Next: head{Seq: max(found.last, found.valid.Last), Hash: found.valid.Hash},
	}
	l.damages = append(l.damages, d)
	return segment{name: n, meta: found.valid, size: size, damage: d}
}

// setOpenAside ends the open segment where its chain does. The next entry starts a new one, with a number never used before.
func (l *Ledger) setOpenAside(found probe, last uint64, now time.Time) error {
	info, err := l.file.Stat()
	if err != nil {
		return err
	}
	since := l.lastTime()
	if found.valid.Count > none {
		since = found.valid.To
	}
	found.plain, found.last = true, max(found.last, last)
	s := l.salvage(l.open.name, found, info.Size(), &l.open.meta)
	s.damage.span(since, now)
	l.sealed = append(l.sealed, s)
	l.head = s.end()
	_ = l.file.Close() // every byte in it was synced when it was written
	l.file, l.open = nil, segment{}
	return nil
}

func (d *damage) span(start, end time.Time) { d.Start, d.End = start.UTC(), end.UTC() }

func (d *damage) untold() bool { return !d.Told }

func (d *damage) fresh() bool { return d != nil && d.At.IsZero() }

func (l *Ledger) damageOf(n name) *damage {
	i := slices.IndexFunc(l.damages, func(d *damage) bool { return d.Segment == n.String() })
	if i < none {
		return nil
	}
	return l.damages[i]
}

func explained(damages []*damage, start head) bool {
	return slices.ContainsFunc(damages, func(d *damage) bool { return d.Next == start })
}

// tell stores the damage before the chain tells it: after a crash in between, the next start tells it.
func (l *Ledger) tell(now time.Time) error {
	if !slices.ContainsFunc(l.damages, (*damage).untold) {
		return nil
	}
	if l.tooOften(now) {
		return ErrRepeated
	}
	var entries []model.Entry
	for _, d := range l.damages {
		if d.untold() {
			entries = append(entries, l.entryOf(d, now))
		}
	}
	b, err := encode(l.head, now, entries)
	if err != nil {
		return err
	}
	for _, step := range []func() error{l.saveDamages, func() error { return l.writeHead(l.head) }, func() error { return l.write(b) }} {
		if err := step(); err != nil {
			return err
		}
	}
	for _, d := range l.damages {
		if d.untold() {
			d.Told = true
			lg.Error(fmt.Sprintf(logDamaged, d))
		}
	}
	return l.saveDamages()
}

func (l *Ledger) entryOf(d *damage, now time.Time) model.Entry {
	if d.fresh() {
		d.At, d.Run = now.UTC(), l.opened
	}
	gap := &model.Gap{Kind: model.GapDamaged, Start: d.Start, End: d.End}
	d.LastHash, d.NextSeq, d.NextHash = d.Valid.Hash, d.Next.Seq, d.Next.Hash
	// A file outside the chain has no entries.
	if d.Valid.First > none && d.Valid.Last < d.Next.Seq {
		d.FirstSeq, d.LastSeq = d.Valid.Last+one, d.Next.Seq
		gap.Lost = d.LastSeq - d.Valid.Last
	}
	return model.Entry{Type: model.EntryGap, Gap: gap, Damage: &d.Damage}
}

// tooOften counts the starts that found damage, not the files: a disk that damages them anew each time needs a person.
func (l *Ledger) tooOften(now time.Time) bool {
	runs := map[time.Time]struct{}{}
	for _, d := range l.damages {
		if !d.fresh() && !d.Run.Equal(l.opened) && now.Sub(d.At) < repeatWindow {
			runs[d.Run] = struct{}{}
		}
	}
	return len(runs) >= maxRuns && slices.ContainsFunc(l.damages, (*damage).fresh)
}

func (d *damage) String() string {
	switch {
	case d.Missing && d.FirstSeq > none:
		return fmt.Sprintf(missingText, d.FirstSeq, d.LastSeq)
	case d.FirstSeq > none:
		return fmt.Sprintf(entriesText, d.File, d.FirstSeq, d.LastSeq)
	default:
		return d.File
	}
}

func (l *Ledger) saveDamages() error {
	return writeJSON(filepath.Join(l.dir, damagedFile), l.damages)
}

// An unreadable list only costs a second report: the damage itself is still there to be found.
func (l *Ledger) readDamages() error {
	raw, err := os.ReadFile(filepath.Join(l.dir, damagedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &l.damages) != nil {
		l.damages = nil
	}
	return nil
}
