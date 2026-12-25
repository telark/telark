package ledger

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases/tests/contract"
	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/tests/releases/testutil"
)

const (
	damagedList = "DAMAGED"
	untold      = `"told":false`
	told        = `"told":true`
	four        = 4
	noJSON      = "{"
	notFull     = "Append = %v, want the ledger to be full"
	changed     = "the damaged segment was changed"
	six         = 6
	step        = 37
)

var days = []string{nameA, nameA, nameB, nameB, nameC, nameC}

// Every byte would take minutes of disk syncs, so a prime step visits each part of the lines.
func TestFlippedByteAnywhere(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	for _, file := range []string{plain22, gzip21, meta21, headFile} {
		raw := read(t, src, file)
		for at := none; at < len(raw); at += step {
			dir := clone(t, src)
			write(t, dir, file, flip(raw, at))
			l, err := ledger.Open(dir, ledger.Options{})
			if err != nil {
				t.Fatalf("%s, byte %d: Open = %v", file, at, err)
			}
			var names []string
			for _, e := range scan(t, l, none) {
				if e.Damage == nil {
					names = append(names, e.Gap.Name)
				}
			}
			if rest := slices.Clone(days); len(names) > len(rest) || !slices.Equal(names[:two], rest[:two]) {
				t.Errorf("%s, byte %d: read %v", file, at, names)
			}
			if len(names) < len(days) && !errors.Is(l.Verify(), ledger.ErrRecorded) {
				t.Errorf("%s, byte %d: read only %v, and no gap says so", file, at, names)
			}
			if file != headFile && !bytes.Equal(read(t, dir, file), flip(raw, at)) {
				t.Errorf("%s, byte %d: the damaged file was changed", file, at)
			}
			add(t, l, start.Add(two*day), nameZ)
			closeLedger(t, l)
		}
	}
}

func TestMissingSegment(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	for name, c := range map[string]struct {
		gone        []string
		names       []string
		first, last uint64
		from, to    time.Time
	}{
		"oldest":           {[]string{gzip20, meta20}, days[two:], one, two, time.Time{}, start.Add(day)},
		"in the middle":    {[]string{gzip21, meta21}, slices.Concat(days[:two], days[four:]), three, four, start, start.Add(two * day)},
		"only its content": {[]string{gzip21}, slices.Concat(days[:two], days[four:]), three, four, start, start.Add(two * day)},
		"all rotated ones": {[]string{gzip20, meta20, gzip21, meta21}, days[four:], one, four, time.Time{}, start.Add(two * day)},
		"the open one":     {[]string{plain22}, days[:four], four + one, six, start.Add(day), time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, src)
			remove(t, dir, c.gone...)
			got := wantDamaged(t, dir, c.names...)
			if got.FirstSeq != c.first || got.LastSeq != c.last || !got.Start.Equal(c.from) || !c.to.IsZero() && !got.End.Equal(c.to) {
				t.Errorf("damage = %+v, want entries %d to %d from %s to %s", got, c.first, c.last, c.from, c.to)
			}
		})
	}
}

// The process holds the file open, and its next entry must not follow what nobody can read.
func TestOpenSegmentDamagedWhileRunning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	raw := flip(read(t, dir, plain22), len(read(t, dir, plain22))-few)
	write(t, dir, plain22, raw)
	wantNames(t, l, days[:six-one]...)
	add(t, l, time.Now(), nameD)
	wantNames(t, l, append(slices.Clone(days[:six-one]), nameD)...)
	if got := damagesOf(t, l); len(got) != one || got[none].FirstSeq != six || got[none].LastSeq != six {
		t.Errorf("damages = %+v, want entry 6", got)
	}
	if !bytes.Equal(read(t, dir, plain22), raw) {
		t.Error(changed)
	}
	closeLedger(t, l)
	wantDamaged(t, dir, append(slices.Clone(days[:six-one]), nameD)...)
}

// The list of damaged files is written first, so each later step can be missing.
func TestCrashWhileSettingAside(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	raw := flip(read(t, src, plain22), few)
	write(t, src, plain22, raw)
	before := read(t, src, headFile)
	done := clone(t, src)
	l := open(t, done, ledger.Options{})
	closeLedger(t, l)
	list := bytes.Replace(read(t, done, damagedList), []byte(told), []byte(untold), one)
	next, err := filepath.Glob(filepath.Join(done, "segments", "*", "*", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	next = slices.DeleteFunc(next, func(path string) bool { return strings.HasSuffix(path, plain22) })
	if len(next) != one {
		t.Fatalf("new segments = %v, want one", next)
	}
	fresh, err := filepath.Rel(done, next[none])
	if err != nil {
		t.Fatal(err)
	}
	entry := read(t, done, fresh)
	for name, files := range map[string]map[string][]byte{
		"only the list":         {headFile: before},
		"an empty new segment":  {fresh: nil, headFile: headJSON(six, strings.Fields(string(raw))[none][:none])},
		"half of the gap entry": {fresh: entry[:halfLine], headFile: headJSON(six, "")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, src)
			write(t, dir, damagedList, list)
			for file, raw := range files {
				write(t, dir, file, raw)
			}
			l := open(t, dir, ledger.Options{})
			if len(damagesOf(t, l)) == none || !errors.Is(l.Verify(), ledger.ErrRecorded) {
				t.Errorf("damages = %+v, Verify = %v", damagesOf(t, l), l.Verify())
			}
			wantNames(t, l, days[:four]...)
		})
	}
}

func TestUnreadableDamageListIsMadeAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	remove(t, dir, meta21)
	closeLedger(t, open(t, dir, ledger.Options{}))
	write(t, dir, damagedList, []byte(noJSON))
	l := open(t, dir, ledger.Options{})
	wantNames(t, l, days...)
	if got := damagesOf(t, l); len(got) != two || got[none].File != got[one].File {
		t.Errorf("damages = %+v, want the same one twice", got)
	}
	closeLedger(t, l)
	remove(t, dir, damagedList)
	write(t, dir, damagedList+"/x", nil)
	if _, err := ledger.Open(dir, ledger.Options{}); err == nil {
		t.Error("opened without its list")
	}
}

// The last entries can be gone with their file while the segment before them is damaged too.
func TestDamagedSegmentBeforeAMissingOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	remove(t, dir, plain22, meta21)
	if got := wantDamaged(t, dir, days[:four]...); got.FirstSeq != four+one || got.LastSeq != six {
		t.Errorf("damage = %+v, want entries 5 and 6 lost", got)
	}
}

// The prune entry that explains the missing oldest entries can itself be in a damaged segment.
func TestDamageBehindAPruneEntry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{Retention: day})
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	prune(t, l, start.Add(day+time.Hour), one)
	add(t, l, start.Add(day), nameC)
	closeLedger(t, l)
	raw := read(t, dir, plain21)
	write(t, dir, plain21, flip(raw, len(raw)-few))
	wantDamaged(t, dir, nameB)
}

// A reader meets damage that another one has set aside meanwhile, or that nobody can record anymore.
func TestDamageFoundByTwoReaders(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	text := unzip(t, read(t, src, gzip21))
	write(t, src, gzip21, zip(t, flip(text, len(text)-few)))
	within := func(t *testing.T, act func(l *ledger.Ledger)) (*ledger.Ledger, error) {
		t.Helper()
		l := open(t, clone(t, src), ledger.Options{})
		return l, l.Scan(none, func(e model.Entry) error {
			if e.Seq == three {
				act(l)
			}
			return nil
		})
	}
	l, err := within(t, func(l *ledger.Ledger) { wantNames(t, l, slices.Concat(days[:three], days[four:])...) })
	if err != nil || len(damagesOf(t, l)) != one {
		t.Errorf("Scan = %v, damages = %+v, want one", err, damagesOf(t, l))
	}
	if _, err := within(t, func(l *ledger.Ledger) { closeLedger(t, l) }); !errors.Is(err, ledger.ErrClosed) {
		t.Errorf("Scan of a closed ledger = %v", err)
	}
}

// A file the disk does not give is not damaged: another try may read it.
func TestUnreadableFileIsNoDamage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	remove(t, dir, gzip21)
	write(t, dir, gzip21+"/x", nil)
	if err := l.Scan(none, func(model.Entry) error { return nil }); !errors.Is(err, syscall.EISDIR) {
		t.Errorf("Scan = %v", err)
	}
	if exists(dir, damagedList) {
		t.Error("the segment was set aside")
	}
	closeLedger(t, l)
	remove(t, dir, meta21, gzip21+"/x", gzip21)
	loop := filepath.Join(dir, gzip21)
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("Open = %v", err)
	}
}

func TestDamageAgainAndAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	for range three {
		write(t, dir, headFile, []byte(noJSON))
		closeLedger(t, open(t, dir, ledger.Options{}))
	}
	closeLedger(t, open(t, dir, ledger.Options{}))
	good, list := read(t, dir, headFile), read(t, dir, damagedList)
	write(t, dir, headFile, []byte(noJSON))
	if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, ledger.ErrRepeated) {
		t.Fatalf("fourth start with damage: %v", err)
	}
	if string(read(t, dir, headFile)) != noJSON || !bytes.Equal(read(t, dir, damagedList), list) {
		t.Error("a refused start changed files")
	}
	write(t, dir, headFile, good)
	wantNames(t, open(t, dir, ledger.Options{}), days...)
}

func TestVolumeThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	broken := flip(read(t, dir, plain22), few)
	write(t, dir, plain22, broken)
	for _, file := range []string{damagedList, headFile} {
		write(t, dir, file+".tmp/x", nil)
		if _, err := ledger.Open(dir, ledger.Options{}); err == nil {
			t.Errorf("opened, but %s cannot be written", file)
		}
		remove(t, dir, file+".tmp/x", file+".tmp")
	}
	if !bytes.Equal(read(t, dir, plain22), broken) {
		t.Error(changed)
	}
	wantDamaged(t, dir, days[:four]...)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Open(file, ledger.Options{}); err == nil {
		t.Error("opened a file as a ledger")
	}
}

func TestDamageOnAFullDisk(t *testing.T) {
	if !testutil.InChild(t) {
		return
	}
	dir := t.TempDir()
	closeLedger(t, threeDays(t, dir))
	broken := flip(read(t, dir, plain22), few)
	write(t, dir, plain22, broken)
	limitFiles(t, halfLine)
	for range two {
		if _, err := ledger.Open(dir, ledger.Options{}); !errors.Is(err, syscall.EFBIG) {
			t.Fatalf("Open on a full disk: %v", err)
		}
	}
	if !bytes.Equal(read(t, dir, plain22), broken) {
		t.Error(changed)
	}
	limitFiles(t, reserve)
	wantDamaged(t, dir, days[:four]...)
}

func TestDamageToAnotherFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	want := model.Damage{File: "journal", Kept: "journal.damaged-1", Start: start, End: start.Add(time.Hour)}
	if err := l.Damaged(start.Add(two*day), want); err != nil {
		t.Fatal(err)
	}
	if got := damagesOf(t, l); len(got) != one || got[none].File != want.File || got[none].Kept != want.Kept || got[none].FirstSeq != none {
		t.Errorf("damages = %+v", got)
	}
	if err := l.Verify(); !errors.Is(err, ledger.ErrRecorded) || !strings.Contains(err.Error(), "the ledger is damaged: a gap records it: journal") {
		t.Errorf("Verify = %v", err)
	}
	closeLedger(t, l)
	if err := l.Damaged(start, want); !errors.Is(err, ledger.ErrClosed) {
		t.Errorf("Damaged after Close: %v", err)
	}
}

// A damaged segment leaves the chain when any other would, and then the ledger is whole again.
func TestDamagedSegmentIsPruned(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	opts := ledger.Options{Retention: day}
	closeLedger(t, threeDays(t, dir))
	remove(t, dir, gzip20)
	write(t, dir, plain21, []byte("x"))
	l := open(t, dir, ledger.Options{})
	wantNames(t, l, days[two:]...)
	closeLedger(t, l)
	l = open(t, dir, opts)
	prune(t, l, start.Add(three*day+time.Hour), three)
	wantNames(t, l)
	if exists(dir, plain21) || exists(dir, gzip21) || exists(dir, meta20) {
		t.Error("files of a pruned segment are left")
	}
	closeLedger(t, l)
	old := time.Now().Add(-two * day).UTC().Format(time.RFC3339)
	list := strings.Split(string(read(t, dir, damagedList)), `"at":"`)
	for i := range list[one:] {
		_, rest, _ := strings.Cut(list[i+one], `"`)
		list[i+one] = old + `"` + rest
	}
	write(t, dir, damagedList, []byte(strings.Join(list, `"at":"`)))
	if err := open(t, dir, opts).Verify(); err != nil {
		t.Errorf("Verify = %v, want nothing damaged that is still kept", err)
	}
}

func TestReportsQuoteNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{})
	for i := range three {
		add(t, l, start.Add(time.Duration(i)*day), contract.Markers()...)
	}
	closeLedger(t, l)
	text := unzip(t, read(t, dir, gzip21))
	write(t, dir, gzip21, zip(t, flip(text, len(text)/two)))
	raw := read(t, dir, plain22)
	write(t, dir, plain22, flip(raw, len(raw)/two))
	l = open(t, dir, ledger.Options{})
	for _, e := range scan(t, l, none) {
		if e.Damage != nil {
			contract.NoMarker(t, "the damage entry", e.Damage.File+e.Damage.Kept+e.Gap.Name)
		}
	}
	err := l.Verify()
	if !errors.Is(err, ledger.ErrRecorded) {
		t.Fatalf("Verify = %v", err)
	}
	contract.NoMarker(t, "Verify", err.Error())
	contract.NoMarker(t, "the list of damaged files", string(read(t, dir, damagedList)))
}

// Nothing rotates while the ledger is full, so the open segment has to go too once it is old enough.
func TestFullLedgerFreesItselfBehindTheFloor(t *testing.T) {
	t.Parallel()
	const room = 6000
	used := int64(room)
	opts := ledger.Options{MaxBytes: reserve + room, Floor: day, Extra: func() int64 { return used }, Drop: func(oldest time.Time) error {
		if oldest.After(start) {
			used = none
		}
		return nil
	}}
	l := open(t, t.TempDir(), opts)
	used = none
	add(t, l, start, nameA, nameB)
	used = room
	if _, err := l.Append(start.Add(day), []model.Entry{named(nameC)}); !errors.Is(err, ledger.ErrFull) {
		t.Fatalf(notFull, err)
	}
	add(t, l, start.Add(two*day), nameD)
	wantChain(t, l, nameD)
}

func TestFloorKeepsRecentHistory(t *testing.T) {
	t.Parallel()
	const room, slack = 6000, 100
	used := int64(none)
	opts := ledger.Options{MaxBytes: reserve + room, Floor: ledger.DefaultFloor, Extra: func() int64 { return used }}
	l := open(t, t.TempDir(), opts)
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB, nameB)
	used = room - slack
	now := start.Add(two * day)
	prune(t, l, now, none)
	if _, err := l.Append(now, []model.Entry{named(nameC)}); !errors.Is(err, ledger.ErrFull) {
		t.Fatalf(notFull, err)
	}
	wantChain(t, l, nameA, nameB, nameB)
	// Older than the floor, the first day can go. The second one cannot.
	prune(t, l, start.Add(ledger.DefaultFloor+time.Hour), one)
	wantChain(t, l, nameB, nameB)
	if _, err := l.Append(start.Add(ledger.DefaultFloor+time.Hour), []model.Entry{named(nameC)}); !errors.Is(err, ledger.ErrFull) {
		t.Fatalf(notFull, err)
	}
}
