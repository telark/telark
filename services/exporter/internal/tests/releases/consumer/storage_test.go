package consumer_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/contract"
	"github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

const (
	older     = "old/1"
	newer     = "new/1"
	lost      = 40
	aDay      = 24 * time.Hour
	positions = 12
	indexed   = 2 * time.Hour
	segment   = "ledger/segments/2026/03/2026-03-02.jsonl"
	headFile  = "ledger/HEAD"
)

func (w *world) noMarker() {
	w.t.Helper()
	for name, raw := range read(w.t, w.dir) {
		contract.NoMarker(w.t, name, string(raw))
	}
}

// reopen starts again with another ledger, but the same files.
func (w *world) reopen(now time.Time, opts ledger.Options) {
	w.t.Helper()
	w.must(w.ledger.Close())
	l, err := ledger.Open(filepath.Join(w.dir, ledgerDir), opts)
	w.must(err)
	w.t.Cleanup(func() { w.must(l.Close()) })
	w.ledger, w.cfg.Ledger = l, l
	w.open(now)
}

func TestValuesStaySealedAndOpenAgain(t *testing.T) {
	t.Parallel()
	w := start(t)
	keys, cases := contract.Keys(t), contract.Cases()
	for i := range cases {
		entry, err := releases.Encode(signingKey, cases[i].Record(uint64(i)+one, releases.Sealing{Keys: keys}))
		w.must(err)
		contract.NoMarker(t, "the stream", entry)
		w.add(entry)
	}
	w.cycle(t0)
	w.must(w.values.Close())
	store, err := values.Open(filepath.Join(w.dir, valuesDir))
	w.must(err)
	t.Cleanup(func() { w.must(store.Close()) })
	stored := w.entries()
	if len(stored) != len(cases) {
		t.Fatalf("entries = %d, want %d", len(stored), len(cases))
	}
	for i := range cases {
		var sealed []releases.Sealed
		changes := stored[i].Record.Write.Changes
		for _, c := range changes {
			for _, hash := range []string{c.Old, c.New, c.Name} {
				if hash == "" {
					continue
				}
				v, ok, err := store.Get(hash)
				if err != nil || !ok || v.KeyID == "" {
					t.Fatalf("a value of %s: %t, %v, key %q", c.Path, ok, err, v.KeyID)
				}
				sealed = append(sealed, v)
			}
		}
		cases[i].Check(t, keys, changes, sealed)
	}
	w.noMarker()
}

// foreign is a record of a version this exporter does not know. What it holds may be plain text.
func (w *world) foreign(producer string, version any) {
	w.t.Helper()
	fields := map[string]any{"p": producer, "s": lost, "at": t0, "r": resource, "ns": namespace, "vals": contract.Markers()}
	if version != nil {
		fields["cv"] = version
	}
	raw, err := json.Marshal(fields)
	w.must(err)
	entry, ok := authz.SignRedisEntry(signingKey, releases.Stream, string(raw))
	if !ok {
		w.t.Fatal("not signed")
	}
	w.add(entry)
}

// withFloor is an exporter that keeps its recent history on a full disk.
func withFloor(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, t.TempDir())
	w.reopen(t0, ledger.Options{MaxBytes: noLimit, Floor: ledger.DefaultFloor, Extra: func() int64 { return w.used() }})
	return w
}

// full runs a cycle on a full disk: nothing may leave the stream then.
func (w *world) full(now time.Time) {
	w.t.Helper()
	before, stored := w.pending(), len(w.entries())
	w.used = func() int64 { return noLimit }
	w.cycle(now)
	w.used = func() int64 { return none }
	if n, now := w.pending(), len(w.entries()); n != before || now != stored {
		w.t.Fatalf("%d of %d stream entries are left, and the ledger went from %d to %d", n, before, stored, now)
	}
}

func (w *world) emptied(now time.Time) {
	w.t.Helper()
	w.cycle(now)
	w.cycle(now)
	if n := w.pending(); n != none {
		w.t.Errorf("%d entries are left in the stream", n)
	}
}

func between(g *model.Gap, start, end time.Time) bool {
	return g.Start.Equal(start) && g.End.Equal(end)
}

func TestAnotherContractVersionBecomesAGap(t *testing.T) {
	t.Parallel()
	w := withFloor(t)
	w.foreign(older, nil)
	w.foreign(newer, releases.Contract+one)
	w.send(first, scope())
	w.full(t0)
	w.emptied(at(time.Minute))
	if w.consumer.Foreign() != two || w.consumer.Refused() != none || w.count(model.EntryScope) != one {
		t.Errorf("foreign = %d, refused = %d, scopes = %d", w.consumer.Foreign(), w.consumer.Refused(), w.count(model.EntryScope))
	}
	w.noMarker()
	w.open(at(aDay))
	w.cycle(at(aDay))
	found := w.gaps(model.GapContract)
	if len(found) != two || found[none].Producer != older || found[one].Producer != newer {
		t.Fatalf("gaps = %+v, want one for each record", found)
	}
	for i := range found {
		if g := &found[i]; g.Record != lost || g.Resource != resource || g.Namespace != namespace || !between(g, t0, t0) {
			t.Errorf("gap = %+v, want record %d", *g, lost)
		}
	}
}

func TestAForeignRecordWithoutATimeGetsOne(t *testing.T) {
	t.Parallel()
	w := start(t)
	entry, ok := authz.SignRedisEntry(signingKey, releases.Stream, "{}")
	if !ok {
		t.Fatal("not signed")
	}
	w.add(entry)
	w.cycle(at(time.Minute))
	if found := w.gaps(model.GapContract); len(found) != one || !found[none].Start.Equal(at(time.Minute)) {
		t.Errorf("gaps = %+v, want one of now", found)
	}
}

// A full stream refuses records, so the recorder drops them, and sends what it lost once there is room: these are its records.
func TestALossOfTheRecorderBecomesAGap(t *testing.T) {
	t.Parallel()
	since, until := at(time.Minute), at(two*time.Minute)
	goesOn := func(w *world) { w.send(first, progress(until.Add(two*time.Minute))) }
	for name, c := range map[string]struct {
		from, to time.Time
		then     func(w *world)
	}{
		"told first":           {from: since, to: until, then: goesOn},
		"after another record": {from: t0, to: until.Add(-time.Second), then: goesOn},
		"its last word":        {from: since, to: until, then: func(*world) {}},
		"its last word before the exporter restarts": {from: since, to: until, then: func(w *world) { w.open(until.Add(time.Minute)) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := withFloor(t)
			w.send(first, scope())
			w.send(first, listed())
			w.cycle(t0)
			w.seqs[first] += lost
			if !c.to.Equal(until) {
				w.send(first, progress(c.to))
			}
			w.send(first, releases.Record{Kind: releases.KindLoss, At: until, Since: since, Lost: lost})
			again := listed()
			again.At, again.Since, again.Reason = until, since, releases.OpenLost
			again.Objects[none].Version = v11
			w.send(first, again)
			w.full(until)
			w.emptied(until.Add(time.Second))
			c.then(w)
			w.emptied(until.Add(two * time.Minute))
			w.emptied(until.Add(two*time.Minute + pairing.DefaultStale + time.Second))
			// The numbers missing are told first, and then the stream that starts over.
			found := w.gaps(model.GapSequence)
			if len(found) != two {
				t.Fatalf("gaps = %+v, want one of the producer and one of the stream", found)
			}
			if g := &found[none]; g.Producer != first || g.Lost != lost || !between(g, c.from, c.to) {
				t.Errorf("gap = %+v, want %d records from %s to %s", *g, lost, c.from, c.to)
			}
			if g := &found[one]; g.Resource != resource || !between(g, since, until) {
				t.Errorf("gap = %+v, want the stream from %s to %s", *g, since, until)
			}
			if changed := w.gaps(model.GapObject); len(changed) != one || changed[none].From != v10 || changed[none].To != v11 {
				t.Errorf("gaps = %+v, want one from %s to %s", changed, v10, v11)
			}
		})
	}
}

func TestTheConsumerGoesOnAfterAFlippedByte(t *testing.T) {
	t.Parallel()
	w := start(t)
	steps := atLater
	for i := range steps {
		w.take(timeOf(i), w.step(i)...)
	}
	files := read(t, w.dir)
	for _, name := range []string{journal, segment, headFile} {
		raw := files[name]
		if len(raw) == none {
			t.Fatalf("no file %s", name)
		}
		for i := range positions {
			pos := len(raw) * i / positions
			t.Run(fmt.Sprintf("%s at %d", name, pos), func(t *testing.T) {
				t.Parallel()
				dir := restored(t, files)
				broken := append([]byte(nil), raw...)
				broken[pos] ^= one
				if err := os.WriteFile(filepath.Join(dir, name), broken, fileMode); err != nil {
					t.Fatal(err)
				}
				next := newWorld(t, dir)
				next.open(timeOf(steps))
				next.seqs = map[string]uint64{first: lost, second: lost}
				next.take(timeOf(steps), next.step(steps)...)
				if n := next.pending(); n != none {
					t.Errorf("%d entries are left in the stream", n)
				}
				if err := next.ledger.Verify(); err != nil && !errors.Is(err, ledger.ErrRecorded) {
					t.Errorf("Verify = %v", err)
				}
			})
		}
	}
}

func TestTheLedgerIsPrunedOnceTheIndexIsSaved(t *testing.T) {
	t.Parallel()
	failed := errors.New("drop failed")
	for name, c := range map[string]struct {
		opts    ledger.Options
		blocked bool
		pruned  bool
	}{
		"by age":               {opts: ledger.Options{Retention: aDay}, pruned: true},
		"not without an index": {opts: ledger.Options{Retention: aDay}, blocked: true},
		"a failed drop waits":  {opts: ledger.Options{Retention: aDay, Drop: func(time.Time) error { return failed }}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			for i := range minutes {
				w.take(timeOf(i), w.step(i)...)
			}
			w.reopen(timeOf(len(minutes)-one), c.opts)
			if c.blocked {
				w.must(os.RemoveAll(filepath.Join(w.dir, indexFile)))
				w.must(os.MkdirAll(filepath.Join(w.dir, indexFile+".tmp", "x"), dirMode))
			}
			for i := range two {
				// What is still to be paired holds the index back, so both sources have to go on.
				now := at(time.Duration(i+two) * aDay)
				w.send(first, progress(now))
				w.send(second, progress(now))
				w.take(now, beat(now))
				rec := scope()
				rec.At = now.Add(indexed)
				w.send(first, rec)
				w.take(rec.At, beat(rec.At))
			}
			if got := w.entries()[none].Seq; c.pruned != (got > one) {
				t.Errorf("the oldest entry is %d, pruned should be %t", got, c.pruned)
			}
		})
	}
}

// Values alone can fill the disk: that must not cost the history of the last days.
func TestAFullDiskLeavesRecentHistory(t *testing.T) {
	t.Parallel()
	w := withFloor(t)
	w.send(first, scope())
	w.cycle(t0)
	w.send(first, progress(at(aDay)))
	w.send(first, listed())
	w.cycle(at(aDay))
	w.used = func() int64 { return noLimit }
	w.send(first, write(at(two*aDay), v10, v11))
	w.cycle(at(two * aDay))
	w.used = func() int64 { return none }
	w.cycle(at(two*aDay + time.Hour))
	found := w.gaps(model.GapLedgerFull)
	if len(found) != one || !between(&found[none], at(aDay), at(two*aDay+time.Hour)) {
		t.Errorf("gaps = %+v, want one while the ledger was full", found)
	}
	if got := w.entries()[none]; got.Seq != one || w.count(model.EntryPrune) != none {
		t.Errorf("the oldest entry is %d, want the first one", got.Seq)
	}
}

func TestChangesAreRecordedWithoutValuesOnceAKeyIsWrong(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, valued(write(t0, v10, v11)))
	w.cycle(t0)
	other := write(t0, v11, v12)
	other.HashKeyID = "another"
	const refusedHash = "refused"
	other.Write.Changes = []releases.Change{{Path: "data.mode", Op: releases.OpAdd, New: refusedHash}}
	other.Values = []releases.Value{{Hash: refusedHash, KeyID: mountedID(), Data: "sealed"}}
	w.send(first, other)
	w.emptied(at(time.Minute))
	for hash, want := range map[string]bool{secretHash: true, refusedHash: false} {
		if _, ok, err := w.values.Get(hash); err != nil || ok != want {
			t.Errorf("value %s: stored %t, %v, want %t", hash, ok, err, want)
		}
	}
	if n := w.count(model.EntryWrite); n != two {
		t.Errorf("writes in the ledger = %d, want %d", n, two)
	}
}
