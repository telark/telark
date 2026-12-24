package ledger

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	epochs = 4
	many   = 20_000

	field    = "data"
	subfield = "data.a"
	firstUID = "u1"
	dirMode  = 0o700
)

func mark(name, uid, path string, epoch uint64) releases.Marker {
	return releases.Marker{Resource: "configmaps", Namespace: "shop", Name: name, UID: uid, Path: path, Epoch: epoch}
}

func erase(t *testing.T, l *ledger.Ledger, at time.Time, markers ...releases.Marker) {
	t.Helper()
	if _, err := l.Append(at, []model.Entry{{Type: model.EntryErase, Erase: &model.Erase{Markers: markers}}}); err != nil {
		t.Fatal(err)
	}
}

func wantErased(t *testing.T, l *ledger.Ledger, epoch uint64, want ...releases.Marker) {
	t.Helper()
	markers, highest := l.Erased()
	got := markers.All()
	slices.SortFunc(got, func(a, b releases.Marker) int { return cmp.Compare(a.Epoch, b.Epoch) })
	if !slices.Equal(got, want) || highest != epoch {
		t.Fatalf("Erased = %d markers, epoch %d, want %d and %d", len(got), highest, len(want), epoch)
	}
}

// Every value of a small world is covered by the merged markers exactly if one of the markers covers it.
func TestMergingKeepsTheCoverage(t *testing.T) {
	t.Parallel()
	paths := []string{"", field, subfield, "data.a.b", "data.ab", "data[0]"}
	uids := []string{"", firstUID, "u2"}
	all := make([]releases.Marker, none, epochs*len(uids)*len(paths))
	for _, path := range paths {
		for _, uid := range uids {
			for epoch := range uint64(epochs) {
				all = append(all, mark(nameA, uid, path, epoch))
			}
		}
	}
	for i := range all {
		for j := range all {
			pair := []releases.Marker{all[i], all[j], mark(nameB, "", field, one), all[j]}
			merged := ledger.Markers{}
			merged.Add(pair...)
			for _, p := range places(paths, uids[one:]) {
				want := slices.ContainsFunc(pair, func(m releases.Marker) bool { return m.Covers(&p) })
				if got := merged.Covers(&p); got != want {
					t.Fatalf("%+v: covered = %t, want %t with %+v", p, got, want, pair)
				}
			}
		}
	}
}

func places(paths, uids []string) []releases.Place {
	names, sides := []string{nameA, nameB, nameC}, []string{releases.SideNew, releases.SideOld, releases.SideName}
	all := make([]releases.Place, none, (epochs+one)*len(names)*len(sides)*len(uids)*len(paths))
	for _, name := range names {
		for _, path := range paths[one:] {
			for _, uid := range uids {
				for _, side := range sides {
					for epoch := range uint64(epochs + one) {
						all = append(all, releases.Place{Resource: "configmaps", Namespace: "shop", Name: name, UID: uid,
							Path: path, Side: side, Epoch: epoch})
					}
				}
			}
		}
	}
	return all
}

func TestMarkersAreMergedAndCarriedOnEachPrune(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{Retention: day}
	l := open(t, dir, opts)
	other := mark(nameB, "", field, two)
	broad := mark(nameA, "", field, three)
	erase(t, l, start, mark(nameA, firstUID, subfield, one), mark(nameA, firstUID, subfield, one))
	erase(t, l, start, other)
	erase(t, l, start, broad)
	wantErased(t, l, three, other, broad)
	for i := range three {
		now := start.Add(time.Duration(i+one) * two * day)
		add(t, l, now, nameC)
		prune(t, l, now.Add(time.Hour), one)
		all := wantChain(t, l, nameC)
		carried := ofType(all, model.EntryPrune)
		if len(carried) != one || len(carried[none].Prune.Markers) != two || len(ofType(all, model.EntryErase)) != none {
			t.Fatalf("prune entries = %+v, want one with both markers", carried)
		}
		wantErased(t, l, three, other, broad)
		closeLedger(t, l)
		l = open(t, dir, opts)
		wantErased(t, l, three, other, broad)
	}
}

// A segment that cannot be deleted shows what is on the disk before the deletion.
func TestMarkersAreCarriedBeforeTheSegmentGoes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{Retention: day})
	m := mark(nameA, "", field, one)
	erase(t, l, start, m)
	add(t, l, start.Add(two*day), nameB)
	path := filepath.Join(dir, gzip20)
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, nameA), dirMode); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Prune(start.Add(two*day + time.Hour)); err == nil {
		t.Fatal("the segment was deleted")
	}
	closeLedger(t, l)
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, meta20)); err != nil {
		t.Fatal(err)
	}
	l = open(t, dir, ledger.Options{})
	carried := ofType(wantChain(t, l, nameB), model.EntryPrune)
	if len(carried) != one || !slices.Equal(carried[none].Prune.Markers, []releases.Marker{m}) {
		t.Errorf("prune entries = %+v, want one with the marker", carried)
	}
}

// One entry may be larger than a segment and than what the ledger keeps free for prune entries.
func TestAGreatManyMarkers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{Retention: day, SegmentBytes: reserve, MaxBytes: many * reserve}
	l := open(t, dir, opts)
	markers := make([]releases.Marker, many)
	for i := range markers {
		path := "data.#0123456789abcdef0123456789abcdef"
		markers[i] = mark(fmt.Sprintf("object-%d", i), "3f0c5a52-7f0e-4c39-9d6c-6d1f0f3f9a11", path, uint64(i+one))
	}
	erase(t, l, start, markers...)
	for i := range two {
		now := start.Add(time.Duration(i+one) * two * day)
		add(t, l, now, nameC)
		prune(t, l, now.Add(time.Hour), one)
		for _, e := range ofType(scan(t, l, none), model.EntryPrune) {
			if len(e.Prune.Markers) != many {
				t.Fatalf("the prune entry carries %d markers", len(e.Prune.Markers))
			}
		}
		closeLedger(t, l)
		l = open(t, dir, opts)
		if err := l.Verify(); err != nil {
			t.Fatal(err)
		}
		wantErased(t, l, many, markers...)
	}
}

func TestMarkersOfADamagedSegment(t *testing.T) {
	t.Parallel()
	m, late := mark(nameA, "", field, one), mark(nameB, "", field, three)
	before := t.TempDir()
	l := open(t, before, ledger.Options{})
	erase(t, l, start, m)
	if _, err := l.Append(start, []model.Entry{{Type: model.EntryWrite, Record: &releases.Record{Epoch: two}}}); err != nil {
		t.Fatal(err)
	}
	wantErased(t, l, two, m)
	add(t, l, start.Add(day), nameC)
	erase(t, l, start.Add(day), late)
	closeLedger(t, l)

	for name, harm := range map[string]func(t *testing.T, dir string){
		"unreadable":    func(t *testing.T, dir string) { t.Helper(); write(t, dir, gzip20, []byte(nameZ)) },
		"gone":          func(t *testing.T, dir string) { t.Helper(); remove(t, dir, gzip20) },
		"an extra file": func(t *testing.T, dir string) { t.Helper(); write(t, dir, plain20, []byte(nameZ)) },
		"while it is read": func(*testing.T, string) {
			// It is harmed further down.
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, before)
			harm(t, dir)
			l := open(t, dir, ledger.Options{})
			write(t, dir, gzip20, []byte(nameZ))
			scan(t, l, none)
			wantErased(t, l, three, m, late)
			closeLedger(t, l)
			wantErased(t, open(t, dir, ledger.Options{}), three, m, late)
		})
	}
}

func TestMarkersOfTheOpenSegmentWhenItIsHarmed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	m := mark(nameA, "", field, one)
	erase(t, l, start, m)
	raw := read(t, dir, plain20)
	raw[len(raw)/two] ^= one
	write(t, dir, plain20, raw)
	scan(t, l, none)
	wantErased(t, l, one, m)
	closeLedger(t, l)
	wantErased(t, open(t, dir, ledger.Options{}), one, m)
}
