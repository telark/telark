package consumer_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	field     = "data.mode"
	besides   = "data.model"
	otherUID  = "u2"
	otherName = "till"
	beforeAll = 1

	hashNew    = "h-new"
	hashOld    = "h-old"
	hashName   = "h-name"
	hashBelow  = "h-below"
	hashAbove  = "h-above"
	hashBeside = "h-beside"
	hashSecond = "h-second"
	hashOther  = "h-other"

	valueFiles = "values/*.jsonl"
	minute     = time.Minute
	publishing = "set"
	// overReserve is more than a full ledger lends to erases.
	overReserve = 1 << 20
)

var allHashes = []string{hashNew, hashOld, hashName, hashBelow, hashAbove, hashBeside, hashSecond, hashOther}

type outcome struct {
	count int
	err   error
}

func boxOf(hash string) string { return "box-of-" + hash }

// with gives a write these changes, and a sealed value to every hash in them.
func with(rec releases.Record, epoch uint64, changes ...releases.Change) releases.Record {
	rec.Write.Changes, rec.HashKeyID, rec.Epoch = changes, "hk", epoch
	for _, c := range changes {
		for _, hash := range []string{c.Old, c.New, c.Name} {
			if hash != "" {
				rec.Values = append(rec.Values, releases.Value{Hash: hash, KeyID: mountedID(), Data: boxOf(hash)})
			}
		}
	}
	return rec
}

func set(path, hash string) releases.Change {
	return releases.Change{Path: path, Op: releases.OpChange, New: hash}
}

func markerOf(id, path string) releases.Marker {
	return releases.Marker{Resource: resource, Namespace: namespace, Name: object, UID: id, Path: path}
}

func order(markers ...releases.Marker) model.Erase {
	return model.Erase{By: alice, Reason: "leaked", Select: object, Markers: markers}
}

// ask runs cycles until the erase is answered.
func (w *world) ask(now time.Time, what model.Erase) outcome {
	w.t.Helper()
	done := make(chan outcome, one)
	go func() {
		n, err := w.consumer.Erase(w.t.Context(), what)
		done <- outcome{n, err}
	}()
	for {
		w.cycle(now)
		select {
		case got := <-done:
			return got
		default:
			runtime.Gosched()
		}
	}
}

func (w *world) erased(now time.Time, want int, markers ...releases.Marker) {
	w.t.Helper()
	if got := w.ask(now, order(markers...)); got.err != nil || got.count != want {
		w.t.Fatalf("Erase = %d, %v, want %d", got.count, got.err, want)
	}
}

func (w *world) wantValues(hashes ...string) {
	w.t.Helper()
	for _, hash := range allHashes {
		_, ok, err := w.values.Get(hash)
		w.must(err)
		if ok != slices.Contains(hashes, hash) {
			w.t.Errorf("value %s is stored: %t", hash, ok)
		}
		if ok {
			continue
		}
		for name, raw := range read(w.t, w.dir) {
			if bytes.Contains(raw, []byte(boxOf(hash))) {
				w.t.Errorf("%s still holds the value %s", name, hash)
			}
		}
	}
}

func (w *world) published() uint64 {
	w.t.Helper()
	if !w.valkey.Exists(releases.EpochKey) {
		return none
	}
	entry, err := w.valkey.Get(releases.EpochKey)
	w.must(err)
	epoch, err := releases.DecodeEpoch(signingKey, entry)
	w.must(err)
	return epoch
}

func (w *world) publish(epoch uint64) {
	w.t.Helper()
	entry, err := releases.EncodeEpoch(signingKey, epoch)
	w.must(err)
	w.must(w.valkey.Set(releases.EpochKey, entry))
}

func (w *world) erasures() []model.Erase {
	w.t.Helper()
	var all []model.Erase
	for _, entry := range w.entries() {
		if entry.Erase != nil {
			all = append(all, *entry.Erase)
		}
	}
	return all
}

func (w *world) valueFile() string {
	w.t.Helper()
	found, err := filepath.Glob(filepath.Join(w.dir, valueFiles))
	w.must(err)
	if len(found) != one {
		w.t.Fatalf("value files = %v, want one", found)
	}
	return found[none]
}

// block puts a directory where the value file was, which nobody can write to, and returns how to undo it.
func (w *world) block() func() {
	path := w.valueFile()
	w.must(os.Rename(path, path+".moved"))
	w.must(os.Mkdir(path, dirMode))
	return func() {
		w.must(os.Remove(path))
		w.must(os.Rename(path+".moved", path))
	}
}

func TestAnEraseTakesWhatItsMarkersCover(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		marker releases.Marker
		left   []string
	}{
		"a field of one object":        {markerOf(uid, field), []string{hashBeside, hashSecond, hashOther}},
		"a field of every object":      {markerOf("", field), []string{hashBeside, hashOther}},
		"a whole object":               {markerOf(uid, ""), []string{hashSecond, hashOther}},
		"a path below what was stored": {markerOf(uid, field+".deep.er"), []string{hashBeside, hashSecond, hashOther}},
		"a field nobody has":           {markerOf("u9", field), allHashes},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			w.send(first, with(write(t0, v10, v11), none,
				releases.Change{Path: field, Op: releases.OpChange, Old: hashOld, New: hashNew, Name: hashName},
				set(field+".deep", hashBelow), set("data", hashAbove), set(besides, hashBeside)))
			second := with(write(t0, v11, v12), none, set(field, hashSecond))
			second.Write.UID = otherUID
			w.send(first, second)
			other := with(write(t0, v12, v13), none, set(field, hashOther))
			other.Write.Name, other.Write.UID = otherName, "u3"
			w.send(first, other)
			w.cycle(t0)
			writes := w.count(model.EntryWrite)

			want := len(allHashes) - len(c.left)
			w.erased(at(minute), want, c.marker, c.marker)
			w.wantValues(c.left...)
			epoch := uint64(at(minute).UnixMilli())
			c.marker.Epoch = epoch
			got := w.erasures()
			if len(got) != one || got[none].By != alice || got[none].Values != want ||
				!slices.Equal(got[none].Markers, []releases.Marker{c.marker}) {
				t.Errorf("erase entries = %+v, want one marker and %d values", got, want)
			}
			if w.published() != epoch || w.count(model.EntryWrite) != writes {
				t.Errorf("epoch = %d, writes = %d, want %d and %d", w.published(), w.count(model.EntryWrite), epoch, writes)
			}
			w.must(w.ledger.Verify())
		})
	}
}

// Each case is what a crash between two steps leaves, with the record of the value back in the stream.
func TestAnEraseGoesOnAfterACrashAtAnyStep(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	old := w.stream()
	w.cycle(t0)
	var asked, recorded map[string][]byte
	w.used = func() int64 {
		if asked == nil {
			asked = read(t, w.dir)
		}
		return none
	}
	w.command = func(name string) error {
		if name == publishing && recorded == nil {
			recorded = read(t, w.dir)
		}
		return nil
	}
	w.erased(at(minute), one, markerOf(uid, field))
	w.used = func() int64 { return none }
	epoch := w.published()
	if raw := recorded[filepath.Join(valuesDir, filepath.Base(w.valueFile()))]; !bytes.Contains(raw, []byte(boxOf(hashNew))) {
		t.Error("the value was wiped before the epoch was published")
	}

	for name, c := range map[string]struct {
		files        map[string][]byte
		epoch, after uint64
		left         []string
	}{
		"before the entry":             {asked, none, none, []string{hashNew}},
		"the entry, not the epoch":     {recorded, none, epoch, nil},
		"the epoch, not the wipe":      {recorded, epoch, epoch, nil},
		"the wipe, not the answer":     {read(t, w.dir), epoch, epoch, nil},
		"an older Valkey file with it": {read(t, w.dir), beforeAll, epoch, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			again := newWorld(t, restored(t, c.files))
			again.add(old[none])
			if c.epoch != none {
				again.publish(c.epoch)
			}
			again.command = func(name string) error {
				if name == "xrange" && again.published() != c.after {
					t.Errorf("the stream is read while the epoch is %d, want %d", again.published(), c.after)
				}
				return nil
			}
			again.open(at(two * minute))
			again.wantValues(c.left...)
			again.cycle(at(two * minute))
			again.wantValues(c.left...)
			if n := again.pending(); n != none || again.count(model.EntryWrite) != one {
				t.Errorf("left in the stream = %d, writes = %d", n, again.count(model.EntryWrite))
			}
		})
	}
}

func TestAnEraseWithoutValkeyIsFinishedLater(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.cycle(t0)
	w.command = func(string) error { return errValkey }
	if got := w.ask(at(minute), order(markerOf(uid, field))); !errors.Is(got.err, errValkey) || errors.Is(got.err, consumer.ErrUnfinished) {
		t.Errorf(wantErr, got.err, errValkey)
	}
	if n := w.count(model.EntryErase); n != none {
		t.Errorf("erase entries = %d before the epoch is known", n)
	}
	w.command = func(name string) error {
		if name == publishing {
			return errValkey
		}
		return nil
	}
	if got := w.ask(at(two*minute), order(markerOf(uid, field))); !errors.Is(got.err, consumer.ErrUnfinished) || !errors.Is(got.err, errValkey) {
		t.Errorf(wantErr, got.err, consumer.ErrUnfinished)
	}
	w.wantValues(hashNew)
	w.command = func(string) error { return nil }
	w.cycle(at(4 * minute))
	w.wantValues()
	if n := w.count(model.EntryErase); n != one || w.published() == none {
		t.Errorf("erase entries = %d, epoch = %d", n, w.published())
	}
}

func TestAFullLedgerStillTakesAnErase(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.reopen(t0, ledger.Options{MaxBytes: noLimit, Floor: ledger.DefaultFloor, Extra: func() int64 { return w.used() }})
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.cycle(t0)

	w.used = func() int64 { return noLimit }
	w.send(first, write(at(minute), v11, v12))
	refused := func(when string) {
		t.Helper()
		if writes, left := w.count(model.EntryWrite), w.pending(); writes != one || left != one {
			t.Errorf("%s the erase: writes = %d, left in the stream = %d, want the full ledger to refuse the second write", when, writes, left)
		}
	}
	w.cycle(at(minute))
	refused("before")
	w.wantValues(hashNew)

	w.erased(at(minute), one, markerOf(uid, field))
	w.wantValues()
	epoch := w.published()
	want := markerOf(uid, field)
	want.Epoch = epoch
	markers, _ := w.ledger.Erased()
	if n := w.count(model.EntryErase); n != one || epoch == none || !slices.Equal(markers.All(), []releases.Marker{want}) {
		t.Errorf("erase entries = %d, epoch = %d, markers = %+v, want %+v", n, epoch, markers.All(), want)
	}
	w.cycle(at(two * minute))
	refused("after")

	w.used = func() int64 { return none }
	w.cycle(at(two * minute))
	if writes, full, left := w.count(model.EntryWrite), len(w.gaps(model.GapLedgerFull)), w.pending(); writes != two || full != one || left != none {
		t.Errorf("with room again: writes = %d, gaps = %d, left in the stream = %d, want two, one and none", writes, full, left)
	}
	w.must(w.ledger.Verify())
}

func TestAnEraseTheDiskRefuses(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.cycle(t0)

	w.used = func() int64 { return noLimit }
	tooLong := order(markerOf(uid, field))
	tooLong.Reason = strings.Repeat("x", overReserve)
	if got := w.ask(at(minute), tooLong); !errors.Is(got.err, ledger.ErrFull) {
		t.Errorf(wantErr, got.err, ledger.ErrFull)
	}
	w.used = func() int64 { return none }
	unblock := w.block()
	if got := w.ask(at(minute), order(markerOf(uid, field))); got.err == nil || errors.Is(got.err, consumer.ErrUnfinished) {
		t.Errorf("Erase = %v without a value store", got.err)
	}
	unblock()
	if n := w.count(model.EntryErase); n != none || w.published() != none {
		t.Errorf("erase entries = %d, epoch = %d, want none", n, w.published())
	}
	w.wantValues(hashNew)

	w.command = func(name string) error {
		if name == publishing {
			unblock = w.block()
		}
		return nil
	}
	answer := make(chan error, one)
	go func() {
		_, err := w.consumer.Erase(t.Context(), order(markerOf(uid, field)))
		answer <- err
	}()
	// The same cycle tries the wipe again, and what still fails then stops the consumer.
	var stopped error
	for stopped == nil {
		stopped = w.consumer.Cycle(t.Context(), at(two*minute))
		runtime.Gosched()
	}
	if err := <-answer; !errors.Is(err, consumer.ErrUnfinished) {
		t.Errorf(wantErr, err, consumer.ErrUnfinished)
	}
	if _, err := consumer.Open(w.cfg, at(two*minute)); err == nil {
		t.Error("a consumer starts without wiping")
	}
	unblock()
	w.open(at(two * minute))
	w.wantValues()
}

func TestAnOlderValkeyFileComesBack(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.cycle(t0)
	w.erased(at(minute), one, markerOf(uid, field))
	epoch, now := w.published(), at(minute)
	for name, load := range map[string]func(){
		"without an epoch": func() { w.valkey.Del(releases.EpochKey) },
		"with an old one":  func() { w.publish(beforeAll) },
		"with a forged one": func() {
			w.must(w.valkey.Set(releases.EpochKey, "99999999999999"))
		},
	} {
		load()
		now = now.Add(minute)
		w.cycle(now)
		if got := w.published(); got != epoch {
			t.Errorf("%s: epoch = %d, want %d", name, got, epoch)
		}
	}

	// A record from before the erase comes again, under a number the consumer does not know.
	w.send(second, with(write(t0, v11, v12), none, set(field, hashSecond)))
	w.cycle(now)
	w.wantValues()
	if n := w.count(model.EntryWrite); n != two {
		t.Errorf("writes = %d, want both changes", n)
	}

	// A volume from before other erases must not lower the epoch, nor use one again.
	higher := uint64(now.Add(time.Hour).UnixMilli())
	w.publish(higher)
	w.cycle(now.Add(minute))
	if got := w.published(); got != higher {
		t.Errorf("epoch = %d, want %d", got, higher)
	}
	w.send(second, with(write(now, v12, v13), higher+one, set(besides, hashBeside)))
	w.cycle(now.Add(minute))
	w.erased(now.Add(two*minute), none, markerOf(uid, field))
	if got := w.published(); got != higher+two {
		t.Errorf("epoch = %d, want one above every record", got)
	}
}

func TestValuesThatArriveAfterTheErase(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.erased(t0, none, markerOf(uid, field))
	epoch := w.published()
	w.send(first, with(write(t0, v10, v11), epoch-one, set(field, hashNew), set(besides, hashBeside)))
	w.send(first, with(write(at(minute), v11, v12), epoch,
		releases.Change{Path: field, Op: releases.OpChange, Old: hashOld, New: hashSecond, Name: hashName}))
	w.cycle(at(minute))
	w.wantValues(hashBeside, hashSecond)
	var kept []string
	for _, entry := range w.entries() {
		if entry.Type == model.EntryWrite {
			for _, c := range entry.Record.Write.Changes {
				kept = append(kept, c.Old+c.New+c.Name)
			}
		}
	}
	if want := []string{hashNew, hashBeside, hashOld + hashSecond + hashName}; !slices.Equal(kept, want) {
		t.Errorf("changes = %v, want %v", kept, want)
	}
	w.open(at(two * minute))
	w.wantValues(hashBeside, hashSecond)
}

func TestAnEraseWhileABatchWaits(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.used = func() int64 { return noLimit }
	w.cycle(t0)
	w.used = func() int64 { return none }
	w.erased(at(minute), one, markerOf(uid, field))
	w.wantValues()
	if n := w.count(model.EntryWrite); n != one {
		t.Errorf("writes = %d, want the one that waited", n)
	}
}

// The erase entry is pruned, then the prune entry that carried its markers, before the consumer starts.
func TestMarkersOutliveTheirSegments(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	dir := t.TempDir()
	l, err := ledger.Open(filepath.Join(dir, ledgerDir), ledger.Options{Retention: day})
	if err != nil {
		t.Fatal(err)
	}
	m := markerOf(uid, field)
	m.Epoch = uint64(t0.UnixMilli())
	erase := order(m)
	add := func(when time.Time, entry model.Entry) {
		if _, err := l.Append(when, []model.Entry{entry}); err != nil {
			t.Fatal(err)
		}
	}
	add(t0, model.Entry{Type: model.EntryErase, Erase: &erase})
	note := model.Entry{Type: model.EntryGap, Gap: &model.Gap{Kind: model.GapObject}}
	for i := range two {
		add(at(time.Duration(i+one)*two*day), note)
		if n, err := l.Prune(at(time.Duration(i+one)*two*day + time.Hour)); err != nil || n != one {
			t.Fatalf("Prune = %d, %v", n, err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	w := newWorld(t, dir)
	now := at(5 * day)
	w.open(now)
	if n := w.count(model.EntryErase); n != none {
		t.Fatalf("erase entries = %d, want none left", n)
	}
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew), set(besides, hashBeside)))
	w.cycle(now)
	w.wantValues(hashBeside)
	if got := w.published(); got != m.Epoch {
		t.Errorf("epoch = %d, want %d", got, m.Epoch)
	}
}

func TestEraseWhileTheConsumerRuns(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, with(write(t0, v10, v11), none, set(field, hashNew)))
	w.cycle(t0)
	ctx, cancel := context.WithCancel(t.Context())
	ended := w.run(ctx)
	if n, err := w.consumer.Erase(t.Context(), order(markerOf(uid, field))); err != nil || n != one {
		t.Errorf("Erase = %d, %v", n, err)
	}
	// By now it most likely waits between two cycles.
	time.Sleep(time.Second / two)
	if n, err := w.consumer.Erase(t.Context(), order(markerOf(uid, field))); err != nil || n != none {
		t.Errorf("Erase = %d, %v", n, err)
	}
	cancel()
	w.must(<-ended)
	w.wantValues()
	if _, err := w.consumer.Erase(t.Context(), order(markerOf(uid, field))); !errors.Is(err, consumer.ErrStopped) {
		t.Errorf(wantErr, err, consumer.ErrStopped)
	}
}

func TestEraseEndsWithItsContext(t *testing.T) {
	t.Parallel()
	w := start(t)
	ctx, cancel := context.WithCancel(t.Context())
	answer := make(chan error, one)
	var got error
	// The epoch of the start is out of the way then, so the next command belongs to the erase.
	w.cycle(t0)
	w.command = func(name string) error {
		if name == "get" && ctx.Err() == nil {
			cancel()
			got = <-answer
		}
		return nil
	}
	go func() {
		_, err := w.consumer.Erase(ctx, order(markerOf(uid, field)))
		answer <- err
	}()
	for ctx.Err() == nil {
		w.cycle(t0)
	}
	if !errors.Is(got, context.Canceled) {
		t.Errorf(wantErr, got, context.Canceled)
	}
	if _, err := w.consumer.Erase(ctx, order(markerOf(uid, field))); !errors.Is(err, context.Canceled) {
		t.Errorf(wantErr, err, context.Canceled)
	}
}

func TestEraseNeedsMarkers(t *testing.T) {
	t.Parallel()
	w := start(t)
	for name, markers := range map[string][]releases.Marker{
		"none": nil, "without an object": {markerOf(uid, field), {Resource: resource}}, "without a resource": {{Name: object}},
	} {
		if _, err := w.consumer.Erase(t.Context(), order(markers...)); !errors.Is(err, consumer.ErrMarkers) {
			t.Errorf("%s: "+wantErr, name, err, consumer.ErrMarkers)
		}
	}
}

func TestAnEpochNobodyCanSign(t *testing.T) {
	t.Parallel()
	w := newWorld(t, t.TempDir())
	w.cfg.SigningKey = ""
	w.open(t0)
	got := w.ask(t0, order(markerOf(uid, field)))
	if !errors.Is(got.err, releases.ErrUnsigned) || !strings.HasPrefix(got.err.Error(), consumer.ErrUnfinished.Error()) {
		t.Errorf(wantErr, got.err, releases.ErrUnsigned)
	}
}
