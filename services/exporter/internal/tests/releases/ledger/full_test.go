package ledger

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	keptHead = headFile + ".damaged-1"
	keptKeys = "keys/periods.json.damaged-2"
	month    = 30 * day
)

func eraseOf(size int) []model.Entry {
	marker := releases.Marker{Resource: "configmaps", Name: nameA, Path: strings.Repeat(nameF, size), Epoch: one}
	return []model.Entry{{Type: model.EntryErase, Erase: &model.Erase{Markers: []releases.Marker{marker}}}}
}

func wantFull(t *testing.T, l *ledger.Ledger, at time.Time, entries []model.Entry, parts ...string) {
	t.Helper()
	_, err := l.Append(at, entries)
	if !errors.Is(err, ledger.ErrFull) {
		t.Fatalf("Append on a full ledger: %v", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("%q does not say %q", err, part)
		}
	}
}

func TestFilesSetAsideCountAndStay(t *testing.T) {
	t.Parallel()
	const room = 5000
	dir := t.TempDir()
	opts := ledger.Options{MaxBytes: reserve + room, Retention: day, Floor: ledger.DefaultFloor}
	l := open(t, dir, opts)
	now := time.Now()
	add(t, l, now, nameA)
	before := l.Size()
	write(t, dir, keptKeys, make([]byte, junkSize))
	if err := l.Damaged(now, model.Damage{File: "periods.json", Kept: filepath.Base(keptKeys), Start: now, End: now}); err != nil {
		t.Fatal(err)
	}
	if grown := l.Size() - before; grown < junkSize {
		t.Errorf("Size grew by %d, want the %d of the file too", grown, junkSize)
	}
	write(t, dir, keptHead, make([]byte, junkSize+one))
	wantFull(t, l, now, []model.Entry{named(strings.Repeat(nameB, room))}, "2 files", "10001 bytes",
		filepath.Join(dir, keptHead)+" (5001 bytes), "+filepath.Join(dir, keptKeys)+" (5000 bytes)", "maxDiskMi")
	closeLedger(t, l)
	l = open(t, dir, opts)
	wantFull(t, l, now, []model.Entry{named(nameB)})
	if _, err := l.Prune(now.Add(month)); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, keptKeys) || !exists(dir, keptHead) {
		t.Fatal("a file set aside was deleted")
	}
	remove(t, dir, keptKeys, keptHead)
	add(t, l, now, nameC)
	wantNames(t, l, nameA, nameC)
}

// keptOf returns the content of every file set aside in place of this one.
func keptOf(t *testing.T, dir, name string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, name) + ".damaged-*")
	if err != nil {
		t.Fatal(err)
	}
	texts := make([]string, len(paths))
	for i, path := range paths {
		texts[i] = string(read(t, filepath.Dir(path), filepath.Base(path)))
	}
	return texts
}

func wantSetAside(t *testing.T, l *ledger.Ledger, dir, junk, manifest string) {
	t.Helper()
	if got := keptOf(t, dir, gzip20); len(got) != one || got[none] != junk {
		t.Errorf("%d copies of the damaged file, want it as it was", len(got))
	}
	if got := keptOf(t, dir, meta20); len(got) != one || got[none] != manifest {
		t.Errorf("manifests = %q, want %q", got, manifest)
	}
	if l.Size() < junkSize {
		t.Errorf("Size = %d without the damaged file", l.Size())
	}
}

func TestDamagedSegmentLeavesTheChainButNotTheVolume(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{Retention: day}
	l := open(t, dir, opts)
	for i, name := range []string{nameA, nameB, nameC} {
		add(t, l, start.Add(time.Duration(i)*day), name)
	}
	closeLedger(t, l)
	junk := strings.Repeat(nameZ, junkSize)
	write(t, dir, gzip20, []byte(junk))
	manifest := string(read(t, dir, meta20))
	l = open(t, dir, opts)
	wantNames(t, l, nameB, nameC)
	if _, err := l.Prune(time.Now().Add(month)); err != nil {
		t.Fatal(err)
	}
	if exists(dir, gzip20) || exists(dir, meta20) {
		t.Error("the damaged segment is still part of the chain")
	}
	wantSetAside(t, l, dir, junk, manifest)
	prunes := ofType(scan(t, l, none), model.EntryPrune)
	if len(prunes) < two {
		t.Fatalf("%d prune entries, want one for each segment", len(prunes))
	}
	for i, e := range prunes {
		if e.Prune.Damaged != (i == none) {
			t.Errorf("prune entry %d says damaged = %t", i, e.Prune.Damaged)
		}
	}
	if len(keptOf(t, dir, gzip21)) != none {
		t.Error("a whole segment was set aside")
	}
	closeLedger(t, l)
	l = open(t, dir, opts)
	if _, err := l.Prune(time.Now().Add(two * month)); err != nil {
		t.Fatal(err)
	}
	wantSetAside(t, l, dir, junk, manifest)
}

func TestSizeLimitDeletesNoDamagedSegment(t *testing.T) {
	t.Parallel()
	const room = 6000
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	closeLedger(t, l)
	write(t, dir, gzip20, []byte(strings.Repeat(nameZ, two*room)))
	l = open(t, dir, ledger.Options{MaxBytes: reserve + room})
	wantNames(t, l, nameB)
	wantFull(t, l, time.Now(), []model.Entry{named(nameC)}, "2 files", "maxDiskMi")
	if exists(dir, gzip20) || len(keptOf(t, dir, gzip20)) != one {
		t.Error("the damaged segment was not kept")
	}
}

// The file that cannot be set aside stays in the chain, and so does its segment.
func TestDamagedSegmentThatCannotBeKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{Retention: day})
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	closeLedger(t, l)
	write(t, dir, gzip20, []byte(nameZ))
	l = open(t, dir, ledger.Options{Retention: day})
	wantNames(t, l, nameB)
	remove(t, dir, gzip20)
	write(t, dir, gzip20+"/x", nil)
	if _, err := l.Prune(time.Now().Add(month)); !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("Prune = %v", err)
	}
	if !exists(dir, gzip20+"/x") {
		t.Error("the damaged file is gone")
	}
}

func TestEraseUsesOnlyItsPartOfTheReserve(t *testing.T) {
	t.Parallel()
	const (
		room  = 1 << 20
		large = 400 << 10
	)
	dir := t.TempDir()
	opts := ledger.Options{MaxBytes: reserve + room, Floor: ledger.DefaultFloor}
	l := open(t, dir, opts)
	erase := func(size int) {
		t.Helper()
		if _, err := l.Append(start, eraseOf(size)); err != nil {
			t.Fatalf("an erase of %d bytes: %v", size, err)
		}
	}
	// With room, an erase takes nothing from the reserve for good.
	erase(large)
	verdict := model.Entry{Type: model.EntryVerdict}
	if _, err := l.Append(start, []model.Entry{verdict}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, keptHead, make([]byte, two*room))
	prune(t, l, start, none)
	wantFull(t, l, start, []model.Entry{verdict})
	erase(large)
	closeLedger(t, l)
	l = open(t, dir, opts)
	wantFull(t, l, start, eraseOf(large))
	wantFull(t, l, start, append(eraseOf(one), verdict))
	erase(one)
	// The other half still takes what tells of damage.
	if err := l.Damaged(start, model.Damage{File: nameD, Start: start, End: start}); err != nil {
		t.Fatal(err)
	}
	if used := l.Size() - two*room; used > two*large+junkSize {
		t.Errorf("the entries take %d bytes", used)
	}
	remove(t, dir, keptHead)
	if _, err := l.Append(start, []model.Entry{verdict}); err != nil {
		t.Errorf("Append with room again: %v", err)
	}
}

func TestRefusedEraseSaysWhyAndLeavesNothing(t *testing.T) {
	t.Parallel()
	const size = 200 << 10
	dir := t.TempDir()
	opts := ledger.Options{MaxBytes: reserve + one, Floor: ledger.DefaultFloor}
	l := open(t, dir, opts)
	// Two markers in one batch take their own size, not twice that of the batch.
	if _, err := l.Append(start, append(eraseOf(size/two), eraseOf(size/two-one)...)); err != nil {
		t.Fatal(err)
	}
	// On a later day it goes into the same segment, so a restart still knows what the erases took.
	if _, err := l.Append(start.Add(day), eraseOf(size)); err != nil {
		t.Fatal(err)
	}
	if exists(dir, gzip20) || exists(dir, plain21) {
		t.Error("a full ledger rotated for an erase")
	}
	for range two {
		seq, hash := l.Head()
		raw := read(t, dir, plain20)
		wantFull(t, l, start.Add(day), eraseOf(size), "of the 524288 reserved for erases 41", "Nothing was erased")
		if again, same := l.Head(); again != seq || same != hash || string(read(t, dir, plain20)) != string(raw) {
			t.Error("a refused erase changed the ledger")
		}
		if markers, _ := l.Erased(); len(markers.All()) != three {
			t.Errorf("%d markers, want three", len(markers.All()))
		}
		closeLedger(t, l)
		l = open(t, dir, opts)
	}
	if err := l.Verify(); err != nil {
		t.Error(err)
	}
}

func TestEraseOnAFullLedgerWithoutAnOpenSegment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{MaxBytes: reserve + one})
	if _, err := l.Append(start, eraseOf(one)); err != nil {
		t.Fatal(err)
	}
	if err := l.Verify(); err != nil || !exists(dir, plain20) {
		t.Errorf("Verify = %v", err)
	}
	dir = t.TempDir()
	l = open(t, dir, ledger.Options{MaxBytes: reserve + one})
	write(t, dir, "segments/2026", nil)
	if _, err := l.Append(start, eraseOf(one)); err == nil {
		t.Error("an erase without a segment to go into")
	}
	if seq, _ := l.Head(); seq != none {
		t.Errorf("HEAD is at %d", seq)
	}
}

func TestFullLedgerCompressesBeforeItStops(t *testing.T) {
	t.Parallel()
	const rounds, size, room = 40, 100 << 10, 3 << 19
	dir := t.TempDir()
	opts := ledger.Options{MaxBytes: reserve + room, Floor: ledger.DefaultFloor}
	l := open(t, dir, opts)
	for range rounds {
		add(t, l, start, strings.Repeat(nameA, size))
	}
	if all := scan(t, l, none); len(all) != rounds {
		t.Errorf("%d entries, want all %d", len(all), rounds)
	}
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
}
