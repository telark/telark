package consumer

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

func openJournal(dir string, limit int64) (*journal, error) {
	if limit <= none {
		limit = defaultJournalBytes
	}
	dir = filepath.Clean(dir)
	if err := durable.MakeDir(filepath.Dir(dir), dir); err != nil {
		return nil, err
	}
	if err := durable.RemoveTemps(dir); err != nil {
		return nil, err
	}
	j := &journal{path: filepath.Join(dir, journalFile), limit: limit}
	if err := j.open(); err != nil {
		return nil, err
	}
	err := j.load()
	if err == nil && j.lost == nil {
		// What a crash left of the last frame goes, and a new file is still there after the next one.
		err = errors.Join(durable.Cut(j.file, j.size), durable.SyncDir(dir))
	}
	if err != nil {
		return nil, errors.Join(err, j.file.Close())
	}
	return j, nil
}

func (j *journal) open() error {
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_RDWR, durable.FileMode)
	j.file = f
	return err
}

// load takes every frame that can be read. Only the last one can be cut short by a crash, which leaves no newline: the
// first frame of a file is never written in place.
func (j *journal) load() error {
	r := bufio.NewReader(j.file)
	for broken := false; ; {
		line, err := r.ReadBytes(newline)
		if errors.Is(err, io.EOF) {
			j.held.Journal = since(j.held.Journal, j.held.Since)
			j.cut = int64(len(line))
			if j.size == none && j.cut > none {
				j.miss(frame{})
			}
			return nil
		}
		if err != nil {
			return err
		}
		f, ok := decode(line)
		if !ok {
			broken = true
			j.miss(frame{})
			continue
		}
		if broken {
			broken = false
			j.miss(f)
		}
		j.held = j.with(f)
		j.size += int64(len(line))
	}
}

// miss stretches the time of what is lost from the last good frame to the next one, if there is one.
func (j *journal) miss(next frame) {
	if j.lost == nil {
		j.lost = &model.Damage{File: journalFile, Start: j.held.At}
	}
	if j.lost.Start.IsZero() {
		j.lost.Start = next.Since
	}
	j.lost.End = next.At
}

// with is what is held once a frame was added.
func (j *journal) with(f frame) frame {
	f.Writes, f.Events = append(j.held.Writes, f.Writes...), append(j.held.Events, f.Events...)
	if !f.Amended {
		f.Late = append(j.held.Late, f.Late...)
	}
	return f
}

// save leaves the file as it was when the disk is full, so it can be called again.
func (j *journal) save(f frame) error {
	line, err := encode(f)
	if err != nil {
		return err
	}
	if j.size == none {
		err := j.rewrite(j.with(f))
		j.base = none
		return err
	}
	if j.size+int64(len(line)) > j.base+j.limit {
		return j.rewrite(j.with(f))
	}
	if err := durable.WriteAt(j.file, j.size, line); err != nil {
		return err
	}
	j.size += int64(len(line))
	j.held = j.with(f)
	return nil
}

func (j *journal) rewrite(f frame) error {
	f.Journal = since(f.Journal, f.Since)
	line, err := encode(f)
	if f.Resume == nil {
		line = nil
	}
	writes, events := none, none
	for err == nil && int64(len(line)) > j.limit && len(f.Writes)+len(f.Events) > none {
		w, e := share(len(f.Writes)), share(len(f.Events))
		f.Writes, f.Events = f.Writes[w:], f.Events[e:]
		writes, events = writes+w, events+e
		line, err = encode(f)
	}
	if err != nil {
		return err
	}
	err = durable.WriteFile(j.path, func(w io.Writer) error {
		_, err := w.Write(line)
		return err
	})
	if err != nil {
		return err
	}
	if writes+events > none {
		lg.Warn(fmt.Sprintf(logDropped, writes, events))
	}
	j.size, j.base, j.held = int64(len(line)), int64(len(line)), f
	return errors.Join(j.file.Close(), j.open())
}

// mend tells what of the journal is gone before a new file takes its place. A crash in between tells it twice.
func (c *Consumer) mend(now time.Time) error {
	j := c.journal
	if j.lost == nil {
		if j.cut > none {
			lg.Warn(fmt.Sprintf(logCut, j.cut))
			c.notes = append(c.notes, model.Entry{Type: model.EntryRecovery, Recovery: &model.Recovery{File: journalFile, Bytes: j.cut}})
		}
		return nil
	}
	lost := *j.lost
	if lost.End.IsZero() {
		lost.End = now
	}
	if lost.Start.IsZero() {
		last, err := c.lastEntry()
		if err != nil {
			return err
		}
		// Without one good frame, anything that was still to be paired then can be missing.
		lost.Start = last.Add(-c.cfg.Pairing.Keep)
	}
	kept, err := durable.Keep(j.path)
	if err != nil {
		return err
	}
	lost.Kept = kept
	if err := c.cfg.Ledger.Damaged(now, lost); err != nil {
		return err
	}
	return j.rewrite(j.held)
}

func share(n int) int { return (n + dropShare - one) / dropShare }

func since(from pairing.Journal, start time.Time) pairing.Journal {
	var kept pairing.Journal
	for _, rec := range from.Writes {
		if !rec.At.Before(start) {
			kept.Writes = append(kept.Writes, rec)
		}
	}
	for _, ev := range from.Events {
		if !ev.Received.Before(start) {
			kept.Events = append(kept.Events, ev)
		}
	}
	return kept
}

func encode(f frame) ([]byte, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	return slices.Concat([]byte(sum(raw)+space), raw, []byte{newline}), nil
}

func decode(line []byte) (frame, bool) {
	var f frame
	hash, raw, _ := bytes.Cut(bytes.TrimSuffix(line, []byte{newline}), []byte(space))
	ok := string(hash) == sum(raw) && json.Unmarshal(raw, &f) == nil && f.Resume != nil
	return f, ok
}

func sum(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}
