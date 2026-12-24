package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (l *Ledger) recover(now time.Time) error {
	if err := errors.Join(durable.RemoveTemps(filepath.Join(l.dir, segmentsDir)), l.readDamages()); err != nil {
		return err
	}
	found, err := l.list()
	if err != nil {
		return err
	}
	disk, headErr := l.readHead()
	if errors.Is(headErr, fs.ErrNotExist) && len(found) == none && len(l.damages) == none {
		return l.writeHead(head{})
	}
	if headErr != nil && !errors.Is(headErr, fs.ErrNotExist) && !errors.Is(headErr, ErrHead) {
		return headErr
	}
	open, err := l.loadAll(found, disk)
	if err != nil {
		return err
	}
	l.link(now)
	if err := l.settle(disk, headErr, open, now); err != nil {
		return err
	}
	l.forget(now)
	return l.tell(now)
}

func (l *Ledger) loadAll(found []files, disk diskHead) (probe, error) {
	for i, f := range found {
		if err := l.load(f, i == len(found)-one, disk.From); err != nil {
			return probe{}, err
		}
	}
	open, err := l.replay(disk)
	if err != nil {
		return open, err
	}
	// The run before may have ended between a prune and its drop.
	l.dropDue = true
	return open, l.sweep()
}

func (l *Ledger) load(f files, last bool, from head) error {
	if d := l.damageOf(f.name); d != nil {
		size, err := l.sizeOf(f.name, extPlain, extGzip, extManifest)
		l.sealed = append(l.sealed, segment{name: f.name, meta: d.Valid, size: size, damage: d})
		return err
	}
	err := fmt.Errorf(segmentFormat, ErrBroken, f.name, errFiles)
	switch {
	case f.plain && last && !f.manifest:
		return l.reopen(f)
	case f.plain && f.gzip && f.manifest:
		err = l.finishSeal(f.name)
	case f.manifest && !f.plain:
		// Without its gzip file this is a prune cut short, which sweep ends, or damage, which link finds.
		err = l.addSealed(f.name, !f.gzip)
	default:
		// No crash leaves files like these.
	}
	if errors.Is(err, ErrBroken) {
		return l.loadDamaged(f.name, from)
	}
	return err
}

func (l *Ledger) loadDamaged(n name, from head) error {
	starts := []head{l.end(), from}
	known, err := l.readManifest(n)
	if err == nil {
		starts = append(starts, known.start())
	} else {
		known = manifest{}
	}
	found, err := l.examineFiles(n, starts)
	if err != nil {
		return err
	}
	size, err := l.sizeOf(n, extPlain, extGzip, extManifest)
	l.sealed = append(l.sealed, l.salvage(n, found, size, &known))
	return err
}

func (l *Ledger) finishSeal(n name) error {
	m, err := l.readManifest(n)
	if err != nil {
		return err
	}
	f, err := os.Open(l.path(n, extPlain))
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, err = io.Copy(sum, f)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != m.SHA256 {
		return fmt.Errorf(segmentFormat, ErrBroken, n, errManifest)
	}
	if err := durable.Remove(l.path(n, extPlain)); err != nil {
		return err
	}
	return l.addSealed(n, false)
}

func (l *Ledger) addSealed(n name, gone bool) error {
	m, err := l.readManifest(n)
	if err != nil {
		return err
	}
	size, err := l.sizeOf(n, extGzip, extManifest)
	if err != nil {
		return err
	}
	l.sealed = append(l.sealed, segment{name: n, meta: m, size: size, gone: gone})
	return nil
}

func (l *Ledger) reopen(f files) error {
	// A gzip file without a manifest was not finished; the plain file still holds everything.
	if f.gzip {
		if err := durable.Remove(l.path(f.name, extGzip)); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(l.path(f.name, extPlain), os.O_RDWR, durable.FileMode)
	if err != nil {
		return err
	}
	l.file = file
	l.open = segment{name: f.name}
	// The run that made the file may have ended before its folder was synced.
	return durable.SyncDir(filepath.Dir(file.Name()))
}

func (l *Ledger) replay(disk diskHead) (probe, error) {
	l.head = l.end()
	if l.file == nil {
		return probe{}, nil
	}
	// HEAD still knows where the segment starts if the one before it is gone.
	starts := []head{l.end(), disk.From, {}}
	if len(l.sealed) == none {
		start, err := l.anchor()
		if err != nil {
			return probe{}, err
		}
		if start.Hash != emptyHash {
			starts = append(starts, start)
		}
	}
	found, err := examine(l.tail(), disk.head, starts)
	l.open.meta, l.open.size = found.valid, found.size
	l.head, l.pruned, l.lent = found.valid.end(), found.valid.Pruned, found.lent
	return found, err
}

func (l *Ledger) tail() io.Reader {
	return io.NewSectionReader(l.file, none, maxOffset)
}

// With every older segment pruned, only the prune entry inside the open one says which hash came before it.
func (l *Ledger) anchor() (head, error) {
	var start head
	err := readLoose(l.tail(), func(e model.Entry) bool {
		if start.Seq == none {
			start.Seq = max(e.Seq, firstSeq) - one
		}
		if e.Prune != nil && e.Prune.LastSeq == start.Seq {
			start.Hash = e.Prune.LastHash
		}
		return start.Seq > none && start.Hash == emptyHash
	})
	return start, err
}

// link looks at each place where one segment ends and the next one starts.
func (l *Ledger) link(now time.Time) {
	all := l.segments()
	at, since := head{}, time.Time{}
	for _, s := range all {
		at.Seq = max(at.Seq, s.meta.Pruned)
	}
	for i, s := range all {
		start, from := s.meta.start(), s.from()
		if from.IsZero() {
			from = now
		}
		follows := start == at
		if i == none {
			// Which hash the pruned entries ended with is for Verify to check.
			follows = start.Seq == at.Seq
		}
		if i > none && all[i-one].damage.fresh() {
			all[i-one].damage.Next = start
			all[i-one].damage.span(since, from)
		} else if !follows && !explained(l.damages, start) {
			l.miss(at, start, since, from)
		}
		at, since = l.linked(s, since, now)
	}
	if l.file == nil {
		l.head = l.end()
	}
}

// linked returns where the next segment should start, and the time of the last entry so far that can be read.
func (l *Ledger) linked(s *segment, since, now time.Time) (head, time.Time) {
	if s.gone {
		start, next := s.meta.start(), s.meta.end()
		*s = l.salvage(s.name, probe{valid: after(start)}, s.size, &s.meta)
		s.damage.Next = next
	}
	if s.meta.Count > none {
		since = s.meta.To
	}
	if s.damage.fresh() {
		s.damage.span(since, now)
	}
	return s.end(), since
}

func (l *Ledger) segments() []*segment {
	all := make([]*segment, none, len(l.sealed)+one)
	for i := range l.sealed {
		all = append(all, &l.sealed[i])
	}
	if l.file != nil {
		all = append(all, &l.open)
	}
	return all
}

// miss stands for entries whose file is gone.
func (l *Ledger) miss(last, next head, start, end time.Time) {
	d := &damage{Damage: model.Damage{File: segmentsDir, Missing: true}, Valid: after(last), Next: next}
	d.span(start, end)
	l.damages = append(l.damages, d)
}

// settle compares what the segments hold with HEAD, which was written last and so counts every acknowledged entry.
func (l *Ledger) settle(disk diskHead, headErr error, open probe, now time.Time) error {
	torn, err := l.torn()
	if err != nil {
		return err
	}
	switch {
	case headErr != nil:
		err = l.headDamaged(now)
	case disk.head == l.head, open.known, l.resumed(disk.head):
		// Whatever follows was never acknowledged.
	case disk.Seq > l.head.Seq && l.file != nil:
		return l.setOpenAside(open, disk.Seq, now)
	case disk.Seq > l.head.Seq:
		next := head{Seq: disk.Seq, Hash: l.head.Hash}
		l.miss(l.head, next, l.lastTime(), now)
		l.head = next
	default:
		headErr, err = ErrHead, l.headDamaged(now)
	}
	if err != nil {
		return err
	}
	return l.finish(disk, headErr != nil, open, torn, now)
}

func (l *Ledger) finish(disk diskHead, headLost bool, open probe, torn int64, now time.Time) error {
	switch {
	case torn > none && headLost:
		// Without HEAD nobody can tell whether what follows the last whole entry was acknowledged.
		return l.setOpenAside(open, l.head.Seq, now)
	case torn > none:
		return l.recovered(torn, now)
	case disk.head != l.head && !slices.ContainsFunc(l.damages, (*damage).untold):
		return l.writeHead(l.head)
	default:
		// With damage to tell, HEAD has to wait for the list that names it.
		return nil
	}
}

// resumed is true after a crash that came between setting the open segment aside and writing HEAD.
func (l *Ledger) resumed(disk head) bool {
	if l.file != nil || len(l.sealed) == none {
		return false
	}
	last := l.sealed[len(l.sealed)-one].damage
	if last.fresh() && disk.Seq > last.Next.Seq {
		last.Next.Seq = disk.Seq
		l.head = last.Next
	}
	return last != nil
}

func (l *Ledger) torn() (int64, error) {
	if l.file == nil {
		return none, nil
	}
	info, err := l.file.Stat()
	if err != nil {
		return none, err
	}
	return info.Size() - l.open.size, nil
}

// The entry is written over the torn bytes: a crash meanwhile leaves a torn line again, never a silent cut.
func (l *Ledger) recovered(torn int64, now time.Time) error {
	file := filepath.Join(segmentsDir, l.open.name.String()+extPlain)
	b, err := encode(l.head, now, []model.Entry{{Type: model.EntryRecovery, Recovery: &model.Recovery{File: file, Bytes: torn}}})
	if err != nil {
		return err
	}
	lg.Warn(fmt.Sprintf(logRecovered, file, torn))
	return l.commit(b)
}

func (l *Ledger) headDamaged(now time.Time) error {
	kept, err := durable.Keep(filepath.Join(l.dir, headFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	d := &damage{Damage: model.Damage{File: headFile, Kept: kept, Missing: err != nil}, Next: l.head}
	d.span(l.lastTime(), now)
	l.damages = append(l.damages, d)
	return nil
}

// forget lets go of damage once its segment is pruned. The entry that told it goes with its own segment.
func (l *Ledger) forget(now time.Time) {
	var kept []*damage
	for _, d := range l.damages {
		if !d.Told || d.Next.Seq > l.pruned || now.Sub(d.At) < repeatWindow {
			kept = append(kept, d)
		}
	}
	l.damages = kept
}

func (l *Ledger) end() head { return l.endBefore(len(l.sealed)) }

func (l *Ledger) lastTime() time.Time {
	if l.open.meta.Count == none && len(l.sealed) > none {
		return l.sealed[len(l.sealed)-one].to()
	}
	return l.open.meta.To
}
