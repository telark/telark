package ledger

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/tests/releases/testutil"
)

const (
	noAccess  = 0o000
	noList    = 0o300
	readOnly  = 0o400
	noChange  = 0o500
	inside    = "/x"
	temp      = ".tmp"
	gzip22    = plain22 + ".gz"
	refused   = "refused-entry"
	quotes    = "the error quotes the entry: %v"
	appendErr = "Append = %v, want %v"
	notDenied = "err = %v, want no permission"
)

// deny returns what gives the owner's rights back, which also happens at the end of the test.
func deny(t *testing.T, path string, mode fs.FileMode) func() {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	set := func(mode fs.FileMode) {
		if err := os.Chmod(path, mode); err != nil {
			t.Error(err)
		}
	}
	set(mode)
	undo := func() { set(info.Mode().Perm()) }
	t.Cleanup(undo)
	return undo
}

// instead puts something else in the place of a file, and returns what brings the file back.
func instead(t *testing.T, path string, put func(path string) error) func() {
	t.Helper()
	aside := filepath.Join(t.TempDir(), "aside")
	moved := os.Rename(path, aside)
	if moved != nil && !errors.Is(moved, fs.ErrNotExist) {
		t.Fatal(moved)
	}
	if err := put(path); err != nil {
		t.Fatal(err)
	}
	return func() {
		err := os.RemoveAll(path)
		if moved == nil {
			err = errors.Join(err, os.Rename(aside, path))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func loop(path string) error { return os.Symlink(path, path) }

func toFolder(path string) error { return os.Symlink(filepath.Dir(path), path) }

func folder(path string) error { return os.MkdirAll(path+inside, durable.DirMode) }

// A pipe opens like a file, but the kernel refuses to read at an offset.
func pipe(path string) error { return syscall.Mkfifo(path, durable.FileMode) }

func contents(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	files := os.DirFS(dir)
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		raw, err := fs.ReadFile(files, path)
		all[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func refuse(t *testing.T, l *ledger.Ledger) error {
	t.Helper()
	_, err := l.Append(start.Add(day), []model.Entry{named(refused)})
	if err == nil {
		t.Fatal("Append reported an entry as stored")
	}
	if strings.Contains(err.Error(), refused) {
		t.Errorf(quotes, err)
	}
	return err
}

var startFaults = map[string]struct {
	single  bool
	prepare func(t *testing.T, dir string)
	fault   func(t *testing.T, dir string) func()
	want    error
}{
	"HEAD cannot be read": {
		fault: func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, headFile), folder) },
		want:  syscall.EISDIR,
	},
	"a damaged HEAD cannot be kept": {
		prepare: func(t *testing.T, dir string) { write(t, dir, headFile, []byte(noJSON)) },
		fault:   func(t *testing.T, dir string) func() { return deny(t, dir, noChange) },
		want:    fs.ErrPermission,
	},
	"the open segment is read-only": {
		fault: func(t *testing.T, dir string) func() { return deny(t, filepath.Join(dir, plain22), readOnly) },
		want:  fs.ErrPermission,
	},
	"the open segment cannot be read": {
		fault: func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, plain22), pipe) },
		want:  syscall.ESPIPE,
	},
	"the only segment cannot be read": {
		single: true,
		fault:  func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, plain20), pipe) },
		want:   syscall.ESPIPE,
	},
	"half a gzip file cannot be removed": {
		prepare: func(t *testing.T, dir string) { write(t, dir, gzip22, []byte(noJSON)) },
		fault:   func(t *testing.T, dir string) func() { return deny(t, filepath.Join(dir, segments), noChange) },
		want:    fs.ErrPermission,
	},
	"a sealed plain file cannot be removed": {
		prepare: func(t *testing.T, dir string) { write(t, dir, plain21, unzip(t, read(t, dir, gzip21))) },
		fault:   func(t *testing.T, dir string) func() { return deny(t, filepath.Join(dir, segments), noChange) },
		want:    fs.ErrPermission,
	},
	"a sealed plain file cannot be opened": {
		fault: func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, plain21), loop) },
		want:  syscall.ELOOP,
	},
	"a sealed plain file cannot be read": {
		fault: func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, plain21), toFolder) },
		want:  syscall.EISDIR,
	},
	"a gzip file cannot be found out about": {
		fault: func(t *testing.T, dir string) func() { return instead(t, filepath.Join(dir, gzip21), loop) },
		want:  syscall.ELOOP,
	},
}

// A disk that fails is no damage: Open changes nothing, and the next one finds everything.
func TestFailedStartChangesNothing(t *testing.T) {
	t.Parallel()
	src, single := t.TempDir(), t.TempDir()
	closeLedger(t, threeDays(t, src))
	l := open(t, single, ledger.Options{})
	add(t, l, start, nameA)
	closeLedger(t, l)
	for name, c := range startFaults {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			from, names := src, days
			if c.single {
				from, names = single, []string{nameA}
			}
			dir := clone(t, from)
			if c.prepare != nil {
				c.prepare(t, dir)
			}
			undo := c.fault(t, dir)
			before := contents(t, dir)
			for range two {
				if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, c.want) {
					t.Fatalf("Open = %v, want %v", err, c.want)
				}
			}
			if after := contents(t, dir); !maps.Equal(after, before) {
				t.Errorf("files changed: %v, want %v", after, before)
			}
			undo()
			l := open(t, dir, ledger.Options{})
			wantNames(t, l, names...)
			if err := l.Verify(); err != nil && !errors.Is(err, ledger.ErrRecorded) {
				t.Error(err)
			}
		})
	}
}

// The manifest went bad while its segment was half sealed: the entries are all still there.
func TestDamagedManifestOfAHalfSealedSegment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	write(t, dir, plain21, unzip(t, read(t, dir, gzip21)))
	write(t, dir, meta21, []byte(noJSON))
	if got := wantDamaged(t, dir, days...); got.FirstSeq != none {
		t.Errorf("damage = %+v, want no lost entry", got)
	}
}

// HEAD can neither be written for certain nor put back, so nothing may follow until the next start.
func TestUnsyncedHeadStopsTheLedger(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	seq, hash := l.Head()
	allow := deny(t, dir, noList)
	if _, err := l.Append(start, []model.Entry{named(refused)}); !errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), refused) {
		t.Fatalf(notDenied, err)
	}
	allow()
	if err := refuse(t, l); !errors.Is(err, ledger.ErrStopped) {
		t.Errorf(appendErr, err, ledger.ErrStopped)
	}
	if gotSeq, gotHash := l.Head(); gotSeq != seq || gotHash != hash {
		t.Errorf("HEAD moved to %d", gotSeq)
	}
	closeLedger(t, l)
	// As after a crash, the entry nobody was told about is whole, so it stays.
	l = open(t, dir, ledger.Options{})
	add(t, l, start, nameB)
	wantChain(t, l, nameA, refused, nameB)
}

func TestRotationGoesOnWhereItFailed(t *testing.T) {
	t.Parallel()
	for name, path := range map[string]string{
		"the new file cannot be made":        plain21,
		"the old file cannot be removed":     plain20,
		"the gzip file cannot be taken back": gzip20,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			l := open(t, dir, ledger.Options{})
			add(t, l, start, nameA)
			at := filepath.Join(dir, path)
			if err := errors.Join(os.RemoveAll(at), folder(at)); err != nil {
				t.Fatal(err)
			}
			for range two {
				_ = refuse(t, l)
			}
			remove(t, dir, path+inside, path)
			add(t, l, start.Add(day), nameB)
			wantChain(t, l, nameA, nameB)
			closeLedger(t, l)
			wantChain(t, open(t, dir, ledger.Options{}), nameA, nameB)
		})
	}
}

// With one file handle left, the new segment is made, but its folder cannot be synced.
func TestNoFileHandleLeft(t *testing.T) {
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	next, err := os.Open(filepath.Clean(dir))
	if err != nil {
		t.Fatal(err)
	}
	free := uint64(next.Fd())
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	limit := old
	limit.Cur = free + one
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	for range two {
		if err := refuse(t, l); !errors.Is(err, syscall.EMFILE) {
			t.Errorf(appendErr, err, syscall.EMFILE)
		}
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	if exists(dir, plain21) {
		t.Error("an empty segment was left behind")
	}
	add(t, l, start, nameA)
	wantChain(t, l, nameA)
}

// No segment is open and the last one is gone: reading must not pass for whole, and the loss is told first.
func TestLastSegmentGoneBetweenTwoFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	write(t, dir, plain21+inside, nil)
	_ = refuse(t, l)
	wantChain(t, l, nameA)
	remove(t, dir, gzip20, meta20)
	if err := l.Verify(); !errors.Is(err, ledger.ErrBroken) || errors.Is(err, ledger.ErrRecorded) {
		t.Errorf("Verify = %v, want damage nobody recorded", err)
	}
	blocked := damagedList + temp
	write(t, dir, blocked+inside, nil)
	if err := l.Scan(none, func(model.Entry) error { return nil }); err == nil {
		t.Error("Scan passed over a missing segment")
	}
	wantNames(t, l)
	if err := l.Verify(); !errors.Is(err, ledger.ErrBroken) {
		t.Errorf("Verify = %v, want damage", err)
	}
	_ = refuse(t, l)
	remove(t, dir, blocked+inside, blocked, plain21+inside, plain21)
	add(t, l, start.Add(day), nameB)
	wantNames(t, l, nameB)
	if got := damagesOf(t, l); len(got) != one || got[none].FirstSeq != one || got[none].LastSeq != one {
		t.Errorf("damages = %+v, want entry 1", got)
	}
}

func TestDamageIsToldBeforeTheNextEntry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	blocked := damagedList + temp
	write(t, dir, blocked+inside, nil)
	if err := l.Damaged(start, model.Damage{File: nameF}); err == nil {
		t.Error("damage was reported as recorded")
	}
	_ = refuse(t, l)
	remove(t, dir, blocked+inside, blocked)
	add(t, l, start, nameB)
	all := wantNames(t, l, nameA, nameB)
	if len(all) != three || all[one].Damage == nil || all[one].Damage.File != nameF {
		t.Errorf("entries = %+v, want the damage between the two", all)
	}
}

func TestFailedDropKeepsTheLedgerFull(t *testing.T) {
	t.Parallel()
	errDrop := errors.New("drop failed")
	extra, fail := int64(none), true
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	add(t, l, start, nameA)
	closeLedger(t, l)
	l = open(t, dir, ledger.Options{
		MaxBytes: reserve + junkSize,
		Extra:    func() int64 { return extra },
		Drop: func(time.Time) error {
			if fail {
				return errDrop
			}
			extra = none
			return nil
		},
	})
	extra = junkSize
	if err := refuse(t, l); !errors.Is(err, errDrop) {
		t.Errorf(appendErr, err, errDrop)
	}
	wantChain(t, l, nameA)
	fail = false
	add(t, l, start, nameB)
	wantChain(t, l, nameA, nameB)
}

func TestFailedPruneRemovesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{Retention: day})
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	write(t, dir, headFile+temp+inside, nil)
	later := start.Add(day + time.Hour)
	if n, err := l.Prune(later); err == nil || n != none {
		t.Errorf("Prune without HEAD = %d, %v", n, err)
	}
	wantChain(t, l, nameA, nameB)
	remove(t, dir, headFile+temp+inside, headFile+temp)
	if n, err := l.Prune(later); err != nil || n != one {
		t.Errorf("Prune = %d, %v", n, err)
	}
	wantChain(t, l, nameB)
}

// The prune entry is stored, but its damaged segment goes only once the disk lets it, and is still kept aside.
func TestPruneOfADamagedSegmentGoesOn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	text := unzip(t, read(t, dir, gzip20))
	broken := zip(t, flip(text, len(text)-few))
	write(t, dir, gzip20, broken)
	l := open(t, dir, ledger.Options{Retention: day})
	wantNames(t, l, slices.Concat(days[:one], days[two:])...)
	allow := deny(t, filepath.Join(dir, segments), noChange)
	if n, err := l.Prune(start.Add(three * day)); !errors.Is(err, fs.ErrPermission) || n != none {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	closeLedger(t, l)
	allow()
	other := filepath.Join(dir, nameF)
	if err := os.Mkdir(other, durable.DirMode); err != nil {
		t.Fatal(err)
	}
	allow = deny(t, other, noAccess)
	if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, fs.ErrPermission) {
		t.Errorf(notDenied, err)
	}
	allow()
	wantNames(t, open(t, dir, ledger.Options{}), days[two:]...)
	kept := slices.DeleteFunc(slices.Collect(maps.Keys(contents(t, dir))), func(path string) bool {
		return !strings.HasPrefix(path, gzip20+".damaged-")
	})
	if len(kept) != one || contents(t, dir)[kept[none]] != string(broken) || exists(dir, gzip20) {
		t.Errorf("kept = %v, want the damaged file only", kept)
	}
}

// Damage counts only once every file of the segment was looked at.
func TestDamageNextToAFailingDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	text := unzip(t, read(t, dir, gzip21))
	write(t, dir, gzip21, zip(t, flip(text, len(text)-few)))
	undo := instead(t, filepath.Join(dir, plain21), loop)
	if err := l.Scan(none, func(model.Entry) error { return nil }); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("Scan = %v", err)
	}
	if exists(dir, damagedList) {
		t.Error("the segment was set aside")
	}
	undo()
	wantNames(t, l, slices.Concat(days[:three], days[four:])...)
	if got := damagesOf(t, l); len(got) != one || got[none].FirstSeq != four || got[none].LastSeq != four {
		t.Errorf("damages = %+v, want entry 4", got)
	}
}

func TestTornLineInASealedSegment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	text := unzip(t, read(t, dir, gzip21))
	write(t, dir, gzip21, zip(t, text[:len(text)-one]))
	if err := l.Verify(); !errors.Is(err, ledger.ErrBroken) || errors.Is(err, ledger.ErrRecorded) {
		t.Errorf("Verify = %v, want damage nobody recorded", err)
	}
	wantNames(t, l, slices.Concat(days[:three], days[four:])...)
	if err := l.Verify(); !errors.Is(err, ledger.ErrRecorded) {
		t.Errorf("Verify = %v, want damage that is recorded", err)
	}
	// What was left of it goes as well, which the gap does not cover.
	remove(t, dir, gzip21)
	if err := l.Verify(); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ledger.ErrRecorded) {
		t.Errorf("Verify = %v, want a missing file", err)
	}
}

func TestScanAfterAnEntryThatIsNotThere(t *testing.T) {
	t.Parallel()
	l := open(t, t.TempDir(), ledger.Options{})
	add(t, l, start, nameA)
	_, hash := l.Head()
	err := l.ScanAfter(two, hash, func(model.Entry, string) error { return nil })
	if !errors.Is(err, ledger.ErrOtherChain) {
		t.Errorf("ScanAfter = %v, want %v", err, ledger.ErrOtherChain)
	}
}
