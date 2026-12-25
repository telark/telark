package consumer_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const otherHashKey = "other"

// otherKey is one a producer has by mistake, or that the exporter is still to get.
var otherKey = releases.NewKey()

// sealed is the contested write with a value that opens only through this record.
func sealed(hash, key string) releases.Record {
	rec := with(write(at(time.Second), v11, v12), none, set("data.mode", hash))
	rec.Values[none].KeyID = keyID(key)
	return rec
}

func otherHashes() releases.Record {
	rec := sealed(hashOther, mountedKey)
	rec.HashKeyID = otherHashKey
	return rec
}

func keyless() releases.Record {
	rec := with(write(at(time.Second), v11, v12), none, releases.Change{Path: "data.mode", Op: releases.OpChange, NoNew: releases.WhyNoKey})
	rec.HashKeyID = ""
	return rec
}

// contested has the exporter know the right keys and the writes before the contested one.
func contested(t *testing.T) *world {
	t.Helper()
	w := start(t)
	w.must(w.cfg.Keys.Check(t.Context()))
	w.send(first, scope())
	for _, producer := range []string{first, second} {
		w.send(producer, listed())
		w.send(producer, with(write(t0, v10, v11), none, set("data.mode", hashNew)))
	}
	w.cycle(t0)
	return w
}

// next starts the exporter again, while the producers go on.
func (w *world) next() *world {
	w.t.Helper()
	n := w.again(t0)
	n.seqs = w.seqs
	return n
}

// copies counts the entries of the contested write, and those naming a value the exporter can open.
func (w *world) copies() (entries, opened int) {
	w.t.Helper()
	for _, entry := range w.entries() {
		if entry.Type != model.EntryWrite || entry.Record.Write.Version != v12 {
			continue
		}
		entries++
		v, found, err := w.values.Get(entry.Record.Write.Changes[none].New)
		w.must(err)
		if found && v.Producer == entry.Record.Producer && v.Seq == entry.Record.Seq && w.cfg.Keys.Holds(v.KeyID) {
			opened++
		}
	}
	return entries, opened
}

func (w *world) wantCopies(entries, opened int) {
	w.t.Helper()
	if gotEntries, gotOpened := w.copies(); gotEntries != entries || gotOpened != opened {
		w.t.Errorf("entries = %d, of which can be opened = %d, want %d and %d", gotEntries, gotOpened, entries, opened)
	}
}

// wantAuthor has the request arrive and its time pass: the write is judged once, whatever its entries.
func (w *world) wantAuthor(user string) {
	w.t.Helper()
	w.take(t0, patch(at(time.Second), user, v11))
	for i := range hours * two {
		now := at(time.Duration(i+one) * minute)
		w.send(first, progress(now))
		w.send(second, progress(now))
		w.take(now, beat(now))
	}
	judged := none
	for _, entry := range w.entries() {
		if v := entry.Verdict; v != nil && v.Row == uid+"@"+v12 {
			if judged++; v.Author != user {
				w.t.Errorf("author = %q, want %q", v.Author, user)
			}
		}
	}
	if judged != one {
		w.t.Errorf("verdicts = %d, want one", judged)
	}
}

func TestTheValueThatOpensIsStoredWhicheverRecordComesFirst(t *testing.T) {
	t.Parallel()
	good := func() releases.Record { return sealed(hashSecond, mountedKey) }
	unknown := func() releases.Record { return sealed(hashOther, otherKey) }
	pauses := map[string]func(w *world) *world{
		"the same cycle": func(w *world) *world { return w },
		"a later cycle": func(w *world) *world {
			w.cycle(t0)
			return w
		},
		"after a restart": func(w *world) *world {
			w.cycle(t0)
			return w.next()
		},
	}
	for name, c := range map[string]struct {
		early, late     func() releases.Record
		entries, opened int
	}{
		"another hashing key, then the right one":  {otherHashes, good, two, one},
		"an unknown value key, then the right one": {unknown, good, two, one},
		"no key, then the right one":               {keyless, good, two, one},
		"another hashing key, then an unknown one": {otherHashes, unknown, two, none},
		"the right key, then another hashing key":  {good, otherHashes, one, one},
		"the right key, then an unknown value key": {good, unknown, one, one},
		"the right key, then none":                 {good, keyless, one, one},
		"the right key twice":                      {good, func() releases.Record { return sealed(hashBeside, mountedKey) }, one, one},
	} {
		for pause, wait := range pauses {
			t.Run(name+"/"+pause, func(t *testing.T) {
				t.Parallel()
				w := contested(t)
				w.send(first, c.early())
				w = wait(w)
				w.send(second, c.late())
				w.cycle(t0)
				w.wantCopies(c.entries, c.opened)
				w.wantAuthor(alice)
				w = w.next()
				w.cycle(at(hours * two * minute))
				w.wantCopies(c.entries, c.opened)
			})
		}
	}
}

// Of a write that changed only a status the journal holds the records.
func TestTheStatusValueThatOpensIsStored(t *testing.T) {
	t.Parallel()
	w := contested(t)
	wrong, right := otherHashes(), sealed(hashSecond, mountedKey)
	wrong.Write.StatusOnly, right.Write.StatusOnly = true, true
	w.send(first, wrong)
	w.cycle(t0)
	w.send(second, right)
	w.cycle(t0)
	w.wantValues(hashNew, hashSecond)
}

// An unknown key can be a rotation the exporter is behind with: its value is kept, and opens once the key is there.
func TestAValueOpensOnceItsKeyArrives(t *testing.T) {
	t.Parallel()
	w := contested(t)
	w.send(first, sealed(hashOther, otherKey))
	w.cycle(t0)
	w.wantCopies(one, none)
	w.must(os.WriteFile(filepath.Join(w.dir, mountedDir, releases.KeyFilePrevious), []byte(mountedKey), fileMode))
	w.mount(otherKey)
	w.must(w.cfg.Keys.Check(t.Context()))
	w.wantCopies(one, one)
	w.send(second, sealed(hashSecond, otherKey))
	w.cycle(t0)
	w.wantCopies(one, one)
	w.next().wantCopies(one, one)
}

func TestAnErasedValueDoesNotComeBackWithTheOtherRecord(t *testing.T) {
	t.Parallel()
	w := contested(t)
	w.send(first, sealed(hashOther, mountedKey))
	w.cycle(t0)
	w.erased(t0, two+one, markerOf(uid, ""))
	late := sealed(hashSecond, mountedKey)
	late.Epoch = w.published() + one
	w.send(second, late)
	w.cycle(t0)
	w.wantCopies(one, none)
	w.wantValues()
}
