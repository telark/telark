package values

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

func Open(dir string) (*Store, error) {
	dir = filepath.Clean(dir)
	if err := durable.MakeDir(filepath.Dir(dir), dir); err != nil {
		return nil, err
	}
	lock, err := durable.Lock(filepath.Join(dir, lockFile))
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir, lock: lock}
	if err := s.load(); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.lock.Close()
}

// Put is safe to repeat: a value delivered twice is stored twice, and erased or dropped with every copy.
func (s *Store) Put(date time.Time, vals []releases.Value) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	if len(vals) == none {
		return nil
	}
	var data []byte
	offsets := make(map[key]int64, len(vals))
	for _, v := range vals {
		line, err := encode(v)
		if err != nil {
			return err
		}
		offsets[keyOf(v.Hash)] = int64(len(data))
		data = append(data, line...)
	}
	d := s.dayAt(dayOf(date))
	if err := s.write(d, data); err != nil {
		return err
	}
	for k, offset := range offsets {
		d.index[k] = d.size + offset
	}
	d.size += int64(len(data))
	return nil
}

func (s *Store) Get(hash string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return noData, false, ErrClosed
	}
	k := keyOf(hash)
	for _, d := range s.days {
		if offset, ok := d.index[k]; ok {
			data, err := s.read(d, offset)
			return data, err == nil, err
		}
	}
	return noData, false, nil
}

// Erase counts stored copies, and match must not call the store. After a crash or an error, run it again: it leaves out what is already gone.
func (s *Store) Erase(match func(hash string) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return none, ErrClosed
	}
	count := none
	for _, d := range s.days {
		n, err := s.eraseDay(d, match)
		count += n
		if err != nil {
			return count, err
		}
	}
	return count, nil
}

func (s *Store) Drop(through time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	for len(s.days) > none && s.days[0].date.Before(dayOf(through)) {
		if err := durable.Remove(s.path(s.days[0])); err != nil {
			return err
		}
		s.days = s.days[one:]
	}
	return nil
}

func (s *Store) Size() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int64
	for _, d := range s.days {
		total += d.size
	}
	return total
}

func dayOf(t time.Time) time.Time {
	return t.UTC().Truncate(oneDay)
}

func (s *Store) path(d *day) string {
	return filepath.Join(s.dir, d.date.Format(dayLayout)+extension)
}

func (s *Store) dayAt(date time.Time) *day {
	i, found := slices.BinarySearchFunc(s.days, date, func(d *day, t time.Time) int { return d.date.Compare(t) })
	if !found {
		s.days = slices.Insert(s.days, i, &day{date: date, index: map[key]int64{}})
	}
	return s.days[i]
}

func (s *Store) write(d *day, data []byte) error {
	f, err := os.OpenFile(s.path(d), os.O_CREATE|os.O_RDWR, durable.FileMode)
	if err != nil {
		return err
	}
	if err = durable.WriteAt(f, d.size, data); err != nil {
		err = errors.Join(err, durable.Cut(f, d.size))
	}
	if err = errors.Join(err, f.Close()); err != nil || d.size > none {
		return err
	}
	return durable.SyncDir(s.dir)
}

func (s *Store) read(d *day, offset int64) (string, error) {
	f, err := os.Open(s.path(d))
	if err != nil {
		return noData, err
	}
	line, err := bufio.NewReader(io.NewSectionReader(f, offset, d.size-offset)).ReadBytes(newline)
	if err = errors.Join(err, f.Close()); err != nil {
		return noData, err
	}
	v, err := decode(line)
	return v.Data, err
}

func (s *Store) eraseDay(d *day, match func(hash string) bool) (int, error) {
	f, err := os.OpenFile(s.path(d), os.O_CREATE|os.O_RDWR, durable.FileMode)
	if err != nil {
		return none, err
	}
	count := none
	_, err = eachLine(f, func(offset int64, line []byte) error {
		if erased(line) {
			return nil
		}
		v, err := decode(line)
		if err != nil {
			// Nobody can tell whether a damaged line was asked for, so it goes too.
			return wipe(f, offset, line)
		}
		if !match(v.Hash) {
			return nil
		}
		if err := wipe(f, offset, line); err != nil {
			return err
		}
		delete(d.index, keyOf(v.Hash))
		count++
		return nil
	})
	return count, errors.Join(err, f.Sync(), f.Close())
}

func (s *Store) load() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		stem, ok := strings.CutSuffix(e.Name(), extension)
		date, err := time.Parse(dayLayout, stem)
		if !ok || err != nil {
			continue
		}
		if err := s.loadDay(s.dayAt(date)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) loadDay(d *day) error {
	f, err := os.OpenFile(s.path(d), os.O_RDWR, durable.FileMode)
	if err != nil {
		return err
	}
	d.size, err = eachLine(f, func(offset int64, line []byte) error {
		if erased(line) {
			return nil
		}
		v, err := decode(line)
		if err != nil {
			// An erase or an append was cut short here, so what is left of the line goes too.
			return wipe(f, offset, line)
		}
		d.index[keyOf(v.Hash)] = offset
		return nil
	})
	if err == nil {
		err = durable.Cut(f, d.size)
	}
	return errors.Join(err, f.Close())
}
