package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Scan ends at the head it started from, and fn may call the ledger. Segments pruned meanwhile are left out.
func (l *Ledger) Scan(fromSeq uint64, fn func(model.Entry) error) error {
	last, _ := l.Head()
	return l.walk(max(fromSeq, firstSeq), last, func(e model.Entry, _ string, _ int) error { return fn(e) })
}

// ScanAfter is Scan for a reader that knows the chain up to seq. It fails if the entry there is not the one it knows.
func (l *Ledger) ScanAfter(seq uint64, hash string, fn func(model.Entry, string) error) error {
	last, _ := l.Head()
	if seq > last {
		return ErrOtherChain
	}
	known := seq == none
	err := l.walk(max(seq, firstSeq), last, func(e model.Entry, at string, _ int) error {
		if known {
			return fn(e, at)
		}
		known = e.Seq == seq && at == hash
		if !known {
			return ErrOtherChain
		}
		return nil
	})
	return err
}

// walk goes on behind a segment that turns out to be damaged. What it held before the damage was read by then.
func (l *Ledger) walk(from, through uint64, fn visit) error {
	for next := from; next <= through; {
		r, s, err := l.segmentWith(next)
		if err == nil && r == nil {
			return nil
		}
		if err == nil {
			var stopped error
			next, stopped, err = visitSegment(r, &s.meta, next, through, fn)
			err = errors.Join(err, r.Close())
			if stopped != nil {
				return stopped
			}
		}
		if err == nil {
			next = s.meta.Last + one
		} else if err := l.setAside(&s, err); err != nil {
			return err
		}
	}
	return nil
}

// visitSegment returns the next entry to read, and keeps the error of fn apart from one of the file.
func visitSegment(r io.Reader, meta *manifest, next, through uint64, fn visit) (at uint64, stopped, err error) {
	last := meta.start()
	err = readChain(r, last, func(e model.Entry, hash string, size int) error {
		last = head{Seq: e.Seq, Hash: hash}
		if e.Seq >= next && e.Seq <= through {
			if stopped = fn(e, hash, size); stopped != nil {
				return errPastTarget
			}
			next = e.Seq + one
		}
		if e.Seq >= through || last == meta.end() {
			return errPastTarget
		}
		return nil
	})
	switch {
	case errors.Is(err, errPastTarget):
		err = nil
	case err == nil && last != meta.end():
		err = brokenAfter(last, errShort)
	default:
		// It was read to its end, or it says itself what is wrong.
	}
	return next, stopped, err
}

// segmentWith returns no reader if nothing that far can be read.
func (l *Ledger) segmentWith(seq uint64) (*segmentReader, segment, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, segment{}, ErrClosed
	}
	for _, s := range l.sealed {
		if (s.damage == nil || s.meta.Count > none) && s.meta.Last >= seq {
			r, err := l.openSealed(&s)
			return r, s, err
		}
	}
	if l.file == nil {
		return nil, segment{}, nil
	}
	r, err := l.openPlain(l.open)
	return r, l.open, err
}

// Verify reads everything again. It also fails for damage that a gap records, and then says so with ErrRecorded.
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
	for _, d := range l.damages {
		row := *d
		s.damages = append(s.damages, &row)
	}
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
		got, err := l.checkSegment(s, f, before)
		if err == nil && i > none && got.meta.start() != at && !explained(s.damages, got.meta.start()) {
			err = errLink
		}
		if err != nil {
			return fmt.Errorf(segmentFormat, ErrBroken, f.name, err)
		}
		if i == none {
			start = got.meta.start()
		}
		at = got.end()
	}
	if at != s.head {
		return brokenAfter(at, errEnd)
	}
	if hash, ok := before[start.Seq]; (!ok || hash != start.Hash) && !explained(s.damages, start) {
		return fmt.Errorf("%w before entry %d: %w", ErrBroken, start.Seq+one, errOldest)
	}
	return s.recorded()
}

func (s *snapshot) recorded() error {
	var err error
	for _, d := range s.damages {
		err = errors.Join(err, fmt.Errorf(knownFormat, ErrBroken, ErrRecorded, d))
	}
	return err
}

func (l *Ledger) checkSegment(s snapshot, f files, before map[uint64]string) (segment, error) {
	if s.file != nil && f.name == s.open.name {
		got, err := readSegment(s.file, s.open.meta, before)
		if err == nil && got.end() != s.open.meta.end() {
			err = errEnd
		}
		return s.open, err
	}
	for _, d := range s.damages {
		if d.Segment == f.name.String() {
			return l.checkDamaged(segment{name: f.name, meta: d.Valid, damage: d}, before)
		}
	}
	return l.checkSealed(f, before)
}

func (l *Ledger) checkSealed(f files, before map[uint64]string) (segment, error) {
	if f.plain || !f.gzip || !f.manifest {
		return segment{}, errFiles
	}
	want, err := l.readManifest(f.name)
	if err != nil {
		return segment{}, err
	}
	r, err := l.openGzip(f.name)
	if err != nil {
		return segment{}, err
	}
	got, err := readSegment(r, want, before)
	if err == nil && !reflect.DeepEqual(got, want) {
		err = errManifest
	}
	return segment{name: f.name, meta: want}, errors.Join(err, r.Close())
}

// checkDamaged reads a damaged segment as far as it was good when the gap was recorded.
func (l *Ledger) checkDamaged(s segment, before map[uint64]string) (segment, error) {
	if s.meta.Count == none {
		return s, nil
	}
	r, err := l.openSealed(&s)
	if err != nil {
		return s, err
	}
	_, _, err = visitSegment(r, &s.meta, s.meta.First, s.meta.Last, func(e model.Entry, _ string, _ int) error {
		if e.Prune != nil {
			before[e.Prune.LastSeq] = e.Prune.LastHash
		}
		return nil
	})
	return s, errors.Join(err, r.Close())
}

func readSegment(r io.Reader, want manifest, before map[uint64]string) (manifest, error) {
	got := after(want.start())
	sum := sha256.New()
	err := readChain(io.TeeReader(r, sum), want.start(), func(e model.Entry, hash string, _ int) error {
		got.add(head{Seq: e.Seq, Hash: hash}, &e)
		if e.Prune != nil {
			before[e.Prune.LastSeq] = e.Prune.LastHash
		}
		return nil
	})
	got.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return got, err
}
