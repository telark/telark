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
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (l *Ledger) recover(now time.Time) error {
	if err := durable.RemoveTemps(filepath.Join(l.dir, segmentsDir)); err != nil {
		return err
	}
	found, err := l.list()
	if err != nil {
		return err
	}
	disk, err := l.readHead()
	if errors.Is(err, fs.ErrNotExist) && len(found) == none {
		return l.writeHead(head{})
	}
	if err != nil {
		return err
	}
	for i, f := range found {
		if err := l.load(f, i == len(found)-one); err != nil {
			return err
		}
	}
	torn := l.replay()
	if torn != nil && !errors.Is(torn, ErrBroken) {
		return torn
	}
	if err := l.checkHead(disk, torn); err != nil {
		return err
	}
	if err := l.settle(disk, torn, now); err != nil {
		return err
	}
	// The run before may have ended between a prune and its drop.
	l.dropDue = true
	return l.sweep()
}

func (l *Ledger) load(f files, last bool) error {
	switch {
	case f.plain && f.gzip && f.manifest:
		return l.finishSeal(f.name)
	case f.plain && last && !f.manifest:
		return l.reopen(f)
	case f.manifest && !f.plain:
		// Without its gzip file this is a prune cut short, which sweep ends, or damage, which Verify names.
		return l.addSealed(f.name)
	default:
		return fmt.Errorf(segmentFormat, ErrBroken, f.name, errFiles)
	}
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
	return l.addSealed(n)
}

func (l *Ledger) addSealed(n name) error {
	m, err := l.readManifest(n)
	if err != nil {
		return err
	}
	size, err := l.sealedSize(n)
	if err != nil {
		return err
	}
	l.sealed = append(l.sealed, segment{name: n, meta: m, size: size})
	l.head = m.end()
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
	return nil
}

func (l *Ledger) replay() error {
	if l.file == nil {
		return nil
	}
	if len(l.sealed) == none {
		start, err := l.anchor()
		if err != nil {
			return err
		}
		l.head = start
	}
	l.open.meta = after(l.head)
	return readChain(l.tail(), l.head, func(e model.Entry, hash string, size int) error {
		l.head = head{Seq: e.Seq, Hash: hash}
		l.open.meta.add(l.head, e.At)
		l.open.size += int64(size)
		if e.Prune != nil {
			l.pruned = e.Prune.LastSeq
		}
		return nil
	})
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

func (l *Ledger) checkHead(disk head, torn error) error {
	// An empty HEAD can only be behind the very first append.
	unwritten := disk == head{} && len(l.sealed) == none && l.open.meta.First == firstSeq
	if disk == l.head || unwritten {
		return nil
	}
	if disk.Seq >= l.head.Seq {
		return errors.Join(fmt.Errorf("%w: HEAD is at entry %d, the segments end at %d", ErrHead, disk.Seq, l.head.Seq), torn)
	}
	known := false
	err := l.walk(disk.Seq, disk.Seq, func(_ model.Entry, hash string, _ int) error {
		known = hash == disk.Hash
		return nil
	})
	if err == nil && !known {
		return fmt.Errorf("%w: entry %d has another hash", ErrHead, disk.Seq)
	}
	return err
}

// The gap entry is written over the torn bytes: a crash meanwhile leaves a torn line again, never a silent cut.
func (l *Ledger) settle(disk head, torn error, now time.Time) error {
	if torn != nil {
		gap := &model.Gap{Kind: model.GapTorn, Start: l.lastTime(), End: now.UTC()}
		b, err := encode(l.head, now, []model.Entry{{Type: model.EntryGap, Gap: gap}})
		if err != nil {
			return err
		}
		return l.commit(b)
	}
	if disk != l.head {
		return l.writeHead(l.head)
	}
	return nil
}

func (l *Ledger) lastTime() time.Time {
	if l.open.meta.Count == none && len(l.sealed) > none {
		return l.sealed[len(l.sealed)-one].meta.To
	}
	return l.open.meta.To
}
