package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Scan ends at the head it started from, and fn may call the ledger. Segments pruned meanwhile are left out.
func (l *Ledger) Scan(fromSeq uint64, fn func(model.Entry) error) error {
	last, _ := l.Head()
	return l.walk(max(fromSeq, firstSeq), last, func(e model.Entry, _ string, _ int) error { return fn(e) })
}

func (l *Ledger) walk(from, through uint64, fn visit) error {
	for next := from; next <= through; {
		r, meta, err := l.segmentWith(next)
		if err != nil {
			return err
		}
		at := meta.start()
		err = readChain(r, at, func(e model.Entry, hash string, size int) error {
			at = head{Seq: e.Seq, Hash: hash}
			if e.Seq > through {
				return errPastTarget
			}
			if e.Seq < next {
				return nil
			}
			return fn(e, hash, size)
		})
		if err == nil && at != meta.end() {
			err = brokenAfter(at, errShort)
		}
		if err := errors.Join(err, r.Close()); err != nil && !errors.Is(err, errPastTarget) {
			return err
		}
		next = meta.Last + one
	}
	return nil
}

func (l *Ledger) segmentWith(seq uint64) (*segmentReader, manifest, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, manifest{}, ErrClosed
	}
	for _, s := range l.sealed {
		if s.meta.Last >= seq {
			r, err := l.openGzip(s.name)
			return r, s.meta, err
		}
	}
	r, err := l.openPlain(l.open)
	return r, l.open.meta, err
}

func (l *Ledger) Verify() error {
	for {
		s, err := l.snapshot()
		if err != nil {
			return err
		}
		err = l.check(s)
		if s.file != nil {
			err = errors.Join(err, s.file.Close())
		}
		// Files that rotation or pruning moved meanwhile look like a break: only a still layout is judged.
		if err == nil || !l.moved(s.layout) {
			return err
		}
	}
}

func (l *Ledger) moved(layout uint64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.layout != layout
}

func (l *Ledger) snapshot() (snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := snapshot{layout: l.layout, head: l.head, open: l.open}
	if err := l.ready(); err != nil {
		return s, err
	}
	var err error
	if s.files, err = l.list(); err != nil || l.file == nil {
		return s, err
	}
	if s.file, err = l.openPlain(l.open); err != nil {
		return s, fmt.Errorf(segmentFormat, ErrBroken, l.open.name, err)
	}
	info, err := s.file.file.Stat()
	if err == nil && info.Size() != l.open.size {
		err = fmt.Errorf(segmentFormat, ErrBroken, l.open.name, errSize)
	}
	if err != nil {
		return s, errors.Join(err, s.file.Close())
	}
	return s, nil
}

func (l *Ledger) check(s snapshot) error {
	// The hash each prune entry left for the segment after it; the first segment follows nothing.
	before := map[uint64]string{none: emptyHash}
	var start, at head
	for i, f := range s.files {
		meta, err := l.checkSegment(s, f, before)
		if err == nil && i > none && meta.start() != at {
			err = errLink
		}
		if err != nil {
			return fmt.Errorf(segmentFormat, ErrBroken, f.name, err)
		}
		if i == none {
			start = meta.start()
		}
		at = meta.end()
	}
	if at != s.head {
		return brokenAfter(at, errEnd)
	}
	if hash, ok := before[start.Seq]; !ok || hash != start.Hash {
		return fmt.Errorf("%w before entry %d: %w", ErrBroken, start.Seq+one, errOldest)
	}
	return nil
}

func (l *Ledger) checkSegment(s snapshot, f files, before map[uint64]string) (manifest, error) {
	if s.file != nil && f.name == s.open.name {
		got, err := readSegment(s.file, s.open.meta, before)
		if err == nil && got.end() != s.open.meta.end() {
			err = errEnd
		}
		return s.open.meta, err
	}
	if f.plain || !f.gzip || !f.manifest {
		return manifest{}, errFiles
	}
	want, err := l.readManifest(f.name)
	if err != nil {
		return want, err
	}
	r, err := l.openGzip(f.name)
	if err != nil {
		return want, err
	}
	got, err := readSegment(r, want, before)
	if err == nil && got != want {
		err = errManifest
	}
	return want, errors.Join(err, r.Close())
}

func readSegment(r io.Reader, want manifest, before map[uint64]string) (manifest, error) {
	got := after(want.start())
	sum := sha256.New()
	err := readChain(io.TeeReader(r, sum), want.start(), func(e model.Entry, hash string, _ int) error {
		got.add(head{Seq: e.Seq, Hash: hash}, e.At)
		if e.Prune != nil {
			before[e.Prune.LastSeq] = e.Prune.LastHash
		}
		return nil
	})
	got.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return got, err
}
