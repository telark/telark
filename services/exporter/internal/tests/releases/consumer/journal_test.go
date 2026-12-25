package consumer_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func (w *world) journal() []byte {
	w.t.Helper()
	raw, err := os.ReadFile(filepath.Join(w.dir, journal))
	w.must(err)
	return raw
}

const junk = "abc\n"

func TestADamagedJournalIsSetAside(t *testing.T) {
	t.Parallel()
	const later = time.Hour
	flip := func(raw []byte, pos int) []byte { raw[pos]++; return raw }
	cases := map[string]struct {
		edit func(raw []byte) []byte
		// cut means that only what a crash left goes. Without it, start and end say when something can be missing.
		cut        bool
		start, end time.Time
	}{
		"cut short": {edit: func(raw []byte) []byte { return raw[:len(raw)-one] }, cut: true},
		"its end is garbage": {
			edit:  func(raw []byte) []byte { return append(raw[:len(raw)-4], junk...) },
			start: at(time.Minute), end: at(later),
		},
		"in the middle": {
			edit:  func(raw []byte) []byte { return flip(raw, bytes.IndexByte(raw, '\n')+two) },
			start: t0, end: at(two * time.Minute),
		},
		"the first frame":        {edit: func(raw []byte) []byte { return flip(raw, one) }, end: at(time.Minute)},
		"all of it":              {edit: func([]byte) []byte { return []byte(junk + junk) }, end: at(later)},
		"cut in the first frame": {edit: func(raw []byte) []byte { return raw[:hours] }, end: at(later)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			w.send(first, scope())
			for i := range two + one {
				w.cycle(at(time.Duration(i) * time.Minute))
			}
			edited := c.edit(w.journal())
			w.must(os.WriteFile(filepath.Join(w.dir, journal), edited, fileMode))
			w.open(at(later))
			w.cycle(at(later))
			w.open(at(later))
			w.cycle(at(later))
			found, cut := w.damages(), w.count(model.EntryRecovery)
			if c.cut != (cut == one) || c.cut != (len(found) == none) {
				t.Fatalf("damages = %+v, %d recoveries, want one of either", found, cut)
			}
			if c.cut {
				return
			}
			w.keptJournal(found[none], edited, c.start, c.end)
		})
	}
}

// keptJournal checks when something can be missing. Without a start there only has to be one.
func (w *world) keptJournal(d model.Damage, edited []byte, start, end time.Time) {
	w.t.Helper()
	if d.File != "journal" || d.Start.IsZero() || !start.IsZero() && !d.Start.Equal(start) || !d.End.Equal(end) {
		w.t.Errorf("damage = %+v, want %s to %s", d, start, end)
	}
	kept, err := os.ReadFile(filepath.Join(w.dir, pairingDir, d.Kept))
	if err != nil || !bytes.Equal(kept, edited) {
		w.t.Errorf("the damaged journal was not kept: %v", err)
	}
}

func (w *world) damages() []model.Damage {
	w.t.Helper()
	var found []model.Damage
	for _, entry := range w.entries() {
		if entry.Damage != nil {
			found = append(found, *entry.Damage)
		}
	}
	return found
}

func TestADamagedJournalThatCannotBeToldStopsTheStart(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.cycle(t0)
	w.must(os.WriteFile(filepath.Join(w.dir, journal), []byte(junk), fileMode))
	w.must(w.ledger.Close())
	if _, err := consumer.Open(w.cfg, t0); !errors.Is(err, ledger.ErrClosed) {
		t.Fatalf(wantErr, err, ledger.ErrClosed)
	}
	if string(w.journal()) != junk {
		t.Error("the damaged journal was changed")
	}
}

// Status-only writes come every minute for hours: the file is rewritten without what no restart needs anymore.
func TestTheJournalIsBounded(t *testing.T) {
	t.Parallel()
	const (
		apart  = 45 * time.Minute
		cycles = 16
		many   = 40
		roomy  = 12 << 10
		tight  = 4 << 10
	)
	cases := []struct {
		name  string
		each  int
		limit int
	}{
		{name: "by age", each: one, limit: roomy},
		{name: "by size", each: many, limit: tight},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, t.TempDir())
			w.cfg.JournalBytes = int64(c.limit)
			w.open(t0)
			w.send(first, scope())
			w.send(first, listed())
			version := 10
			for i := range cycles {
				now := at(time.Duration(i) * apart)
				events := []model.Event{beat(now)}
				for range c.each {
					w.send(first, status(now, strconv.Itoa(version), strconv.Itoa(version+one)))
					event := patch(now, alice, strconv.Itoa(version))
					event.Subresource = model.SubStatus
					events = append(events, event)
					version++
				}
				w.send(first, progress(now))
				w.take(now, events...)
				if n := len(w.journal()); n > two*c.limit {
					t.Fatalf("journal = %d bytes after cycle %d, want at most %d", n, i, two*c.limit)
				}
			}
			raw := w.journal()
			if bytes.Contains(raw, []byte(`"pv":"10"`)) {
				t.Error("the oldest write is still held")
			}
			if !bytes.Contains(raw, []byte(`"v":"`+strconv.Itoa(version)+`"`)) {
				t.Error("the newest write is not held")
			}
			end := at(cycles * apart)
			w.open(end)
			w.take(end, beat(end))
			w.must(w.ledger.Verify())
		})
	}
}

// An error of the disk that is not for lack of room ends the consumer, and the next one repeats the batch.
func TestAFailedJournalStopsTheConsumer(t *testing.T) {
	t.Parallel()
	cases := map[string]func(w *world){
		"at the next frame": func(w *world) { w.must(w.consumer.Close()) },
		"at a rewrite":      func(w *world) { w.must(os.MkdirAll(filepath.Join(w.dir, journal+".tmp"), dirMode)) },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, t.TempDir())
			w.cfg.JournalBytes = one
			if name == "at the next frame" {
				w.cfg.JournalBytes = none
			}
			next, err := consumer.Open(w.cfg, t0)
			w.must(err)
			w.consumer = next
			w.send(first, scope())
			breakIt(w)
			if err := w.consumer.Cycle(t.Context(), t0); err == nil {
				t.Fatal("the cycle went on without its journal")
			}
			if n := w.pending(); n != one {
				t.Errorf("entries in the stream = %d, want the one not stored", n)
			}
		})
	}
}
