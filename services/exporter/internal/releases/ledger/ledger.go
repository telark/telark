package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func Open(dir string, opts Options) (*Ledger, error) {
	if opts.SegmentBytes <= none {
		opts.SegmentBytes = defaultSegmentBytes
	}
	dir = filepath.Clean(dir)
	if err := durable.MakeDir(filepath.Dir(dir), filepath.Join(dir, segmentsDir)); err != nil {
		return nil, err
	}
	lock, err := durable.Lock(filepath.Join(dir, lockFile))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	l := &Ledger{dir: dir, opts: opts, lock: lock, opened: now.UTC()}
	if err := errors.Join(l.recover(now), l.countKept()); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

func (l *Ledger) Append(now time.Time, entries []model.Entry) ([]uint64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ready(); err != nil {
		return nil, err
	}
	if len(entries) == none {
		return nil, nil
	}
	if err := l.tell(now); err != nil {
		return nil, err
	}
	b, err := encode(l.head, now, entries)
	if err != nil {
		return nil, err
	}
	write := l.write
	if need := int64(len(b.data)); l.over(need) {
		if l.lends(entries, need) {
			write = l.writeFull
		} else if err := l.makeRoom(now, need); err != nil {
			return nil, l.refused(err, entries, need)
		}
	}
	// Making room appends prune entries, so the batch may no longer follow the head.
	if b.prev != l.head {
		if b, err = encode(l.head, now, entries); err != nil {
			return nil, err
		}
	}
	if err := write(b); err != nil {
		return nil, err
	}
	return b.seqs(), nil
}

func (l *Ledger) Head() (uint64, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.head.Seq, l.head.Hash
}

func (l *Ledger) Size() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stored()
}

func (l *Ledger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	var err error
	if l.file != nil {
		err = l.file.Close()
	}
	return errors.Join(err, l.lock.Close())
}

func (l *Ledger) ready() error {
	if l.closed {
		return ErrClosed
	}
	if l.failed != nil {
		return fmt.Errorf(wrapFormat, ErrStopped, l.failed)
	}
	disk, err := l.readHead()
	if err != nil {
		return err
	}
	if disk.head != l.head {
		return ErrOtherWriter
	}
	return nil
}

func (l *Ledger) stored() int64 {
	total := l.open.size
	for _, s := range l.sealed {
		total += s.size
	}
	for _, size := range l.kept {
		total += size
	}
	return total
}

func (l *Ledger) write(b batch) error {
	if err := l.rotate(b.at, int64(len(b.data))); err != nil {
		return err
	}
	return l.store(b)
}

// writeFull does not rotate while a segment is open: compressing it needs more room than a full disk has.
func (l *Ledger) writeFull(b batch) error {
	if l.file == nil || l.sealing {
		if err := l.rotate(b.at, int64(len(b.data))); err != nil {
			return err
		}
	}
	return l.store(b)
}

func (l *Ledger) store(b batch) error {
	before := l.head
	if err := l.commit(b); err != nil {
		return errors.Join(err, l.undo(before))
	}
	return nil
}

func (l *Ledger) commit(b batch) error {
	if err := durable.WriteAt(l.file, l.open.size, b.data); err != nil {
		return err
	}
	last := b.lines[len(b.lines)-one]
	if err := l.writeHead(last); err != nil {
		return err
	}
	for i, line := range b.lines {
		l.open.meta.add(line, &b.entries[i])
		l.lent = lend(l.lent, b.entries[i].Type, b.sizes[i])
	}
	l.open.size += int64(len(b.data))
	l.head = last
	return nil
}

// HEAD goes back first: a crash in between then leaves it behind the segment, which Open repairs.
func (l *Ledger) undo(before head) error {
	disk, err := l.readHead()
	if err == nil && disk.head != before {
		err = l.writeHead(before)
	}
	if err == nil {
		err = durable.Cut(l.file, l.open.size)
	}
	l.failed = err
	return err
}

func (l *Ledger) readHead() (diskHead, error) {
	var h diskHead
	raw, err := os.ReadFile(filepath.Join(l.dir, headFile))
	if err != nil {
		return h, err
	}
	if json.Unmarshal(raw, &h) != nil {
		return diskHead{}, fmt.Errorf(wrapFormat, ErrHead, errJSON)
	}
	return h, nil
}

func (l *Ledger) writeHead(h head) error {
	disk := diskHead{head: h}
	if l.file != nil {
		disk.From = l.open.meta.start()
	}
	return writeJSON(filepath.Join(l.dir, headFile), disk)
}

func writeJSON(path string, v any) error {
	return durable.WriteFile(path, func(w io.Writer) error {
		return json.NewEncoder(w).Encode(v)
	})
}
