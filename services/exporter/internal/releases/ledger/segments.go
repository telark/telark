package ledger

import (
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

func dayOf(t time.Time) time.Time {
	return t.UTC().Truncate(oneDay)
}

func (n name) String() string {
	day := n.day.Format(dayLayout)
	if n.index == none {
		return day
	}
	return day + dot + strconv.Itoa(n.index)
}

func (n name) compare(other name) int {
	return cmp.Or(n.day.Compare(other.day), cmp.Compare(n.index, other.index))
}

func parseName(s string) (name, bool) {
	stem, suffix, numbered := strings.Cut(s, dot)
	day, err := time.Parse(dayLayout, stem)
	if err != nil || !numbered {
		return name{day: day}, err == nil
	}
	index, err := strconv.ParseUint(suffix, decimal, indexBits)
	return name{day: day, index: int(index)}, err == nil
}

func (l *Ledger) path(n name, ext string) string {
	return filepath.Join(l.dir, segmentsDir, n.String()+ext)
}

func (l *Ledger) list() ([]files, error) {
	root := filepath.Join(l.dir, segmentsDir)
	found := map[name]files{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, ext := range []string{extPlain, extGzip, extManifest} {
			stem, ok := strings.CutSuffix(rel, ext)
			n, valid := parseName(stem)
			if !ok || !valid {
				continue
			}
			f := found[n]
			f.name = n
			f.plain = f.plain || ext == extPlain
			f.gzip = f.gzip || ext == extGzip
			f.manifest = f.manifest || ext == extManifest
			found[n] = f
		}
		return nil
	})
	return slices.SortedFunc(maps.Values(found), func(a, b files) int { return a.name.compare(b.name) }), err
}

func (l *Ledger) readManifest(n name) (manifest, error) {
	var m manifest
	raw, err := os.ReadFile(l.path(n, extManifest))
	if err != nil {
		return m, err
	}
	if json.Unmarshal(raw, &m) != nil {
		return m, fmt.Errorf(segmentFormat, ErrBroken, n, errJSON)
	}
	return m, nil
}

func (l *Ledger) sizeOf(n name, exts ...string) (int64, error) {
	var total int64
	for _, ext := range exts {
		info, err := os.Stat(l.path(n, ext))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return none, err
		}
		total += info.Size()
	}
	return total, nil
}

func (l *Ledger) rotate(now time.Time, need int64) error {
	if l.file != nil && l.rotationDue(now, need) {
		if err := l.seal(); err != nil {
			return err
		}
	}
	if l.file == nil {
		return l.create(now)
	}
	return nil
}

func (l *Ledger) rotationDue(now time.Time, need int64) bool {
	full := l.open.meta.Count > none && l.open.size+need > l.opts.SegmentBytes
	return l.sealing || full || dayOf(now).After(l.open.name.day)
}

func (l *Ledger) create(now time.Time) error {
	n := name{day: dayOf(now)}
	if len(l.sealed) > none {
		// A clock set back stays on the last day, so names keep sorting in chain order.
		last := l.sealed[len(l.sealed)-one].name
		if !n.day.After(last.day) {
			n = name{day: last.day, index: last.index + one}
		}
	}
	path := l.path(n, extPlain)
	if err := durable.MakeDir(l.dir, filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, durable.FileMode)
	if err != nil {
		return err
	}
	if err := durable.SyncDir(filepath.Dir(path)); err != nil {
		return errors.Join(err, f.Close(), durable.Remove(path))
	}
	l.layout++
	l.file = f
	l.open = segment{name: n, meta: after(l.head)}
	return nil
}

// Every step can run again: while sealing stays set, nothing is appended to a half-sealed segment.
func (l *Ledger) seal() error {
	if err := l.sweep(); err != nil {
		return err
	}
	l.sealing = true
	l.layout++
	done := l.open
	if done.meta.Count > none {
		if err := l.compress(&done); err != nil {
			undone := l.unseal(done.name)
			l.sealing = undone != nil
			return errors.Join(err, undone)
		}
	}
	if err := durable.Remove(l.path(done.name, extPlain)); err != nil {
		return err
	}
	if done.meta.Count > none {
		l.sealed = append(l.sealed, done)
	}
	_ = l.file.Close() // read only since its last sync, and already unlinked
	l.file, l.open, l.sealing = nil, segment{}, false
	return nil
}

// A full disk must not leave the segment closed: the prune entry that frees space has to go into it.
func (l *Ledger) unseal(n name) error {
	for _, ext := range []string{extManifest, extGzip} {
		if err := durable.Remove(l.path(n, ext)); err != nil {
			return err
		}
	}
	return nil
}

func (l *Ledger) compress(s *segment) error {
	sum := sha256.New()
	err := durable.WriteFile(l.path(s.name, extGzip), func(w io.Writer) error {
		zw := gzip.NewWriter(w)
		_, err := io.Copy(io.MultiWriter(zw, sum), io.NewSectionReader(l.file, none, s.size))
		return errors.Join(err, zw.Close())
	})
	if err != nil {
		return err
	}
	s.meta.SHA256 = hex.EncodeToString(sum.Sum(nil))
	if err := writeJSON(l.path(s.name, extManifest), s.meta); err != nil {
		return err
	}
	s.size, err = l.sizeOf(s.name, extGzip, extManifest)
	return err
}

func (l *Ledger) openSegment(n name, ext string) (*segmentReader, error) {
	if ext == extPlain {
		return l.openPlain(segment{name: n, size: maxOffset})
	}
	return l.openGzip(n)
}

func (l *Ledger) openSealed(s *segment) (*segmentReader, error) {
	if s.damage != nil && s.damage.Plain {
		return l.openSegment(s.name, extPlain)
	}
	return l.openGzip(s.name)
}

func (l *Ledger) openPlain(s segment) (*segmentReader, error) {
	f, err := os.Open(l.path(s.name, extPlain))
	if err != nil {
		return nil, err
	}
	return &segmentReader{Reader: io.NewSectionReader(f, none, s.size), file: f}, nil
}

func (l *Ledger) openGzip(n name) (*segmentReader, error) {
	f, err := os.Open(l.path(n, extGzip))
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return &segmentReader{Reader: zr, file: f}, nil
}

func (r *segmentReader) Close() error {
	return r.file.Close()
}
