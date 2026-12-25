package ledger

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func flip(raw []byte, at int) []byte {
	out := bytes.Clone(raw)
	out[at] ^= one
	return out
}

func threeDays(t *testing.T, dir string) *ledger.Ledger {
	t.Helper()
	l := open(t, dir, ledger.Options{})
	for i, name := range []string{nameA, nameB, nameC} {
		add(t, l, start.Add(time.Duration(i)*day), name, name)
	}
	return l
}

func tamperings() map[string]func(t *testing.T, dir string) {
	return map[string]func(t *testing.T, dir string){
		"flipped byte in the open segment": func(t *testing.T, dir string) {
			raw := read(t, dir, plain22)
			write(t, dir, plain22, flip(raw, len(raw)/two))
		},
		"removed line in the open segment": func(t *testing.T, dir string) {
			raw := read(t, dir, plain22)
			write(t, dir, plain22, raw[bytes.IndexByte(raw, '\n')+one:])
		},
		"rewritten open segment of the same size": func(t *testing.T, dir string) {
			raw := string(read(t, dir, plain22))
			first, _, _ := strings.Cut(raw, newline)
			fake := named("X")
			fake.Seq, fake.At = three*two, start.Add(two*day)
			write(t, dir, plain22, []byte(first+newline+line(t, strings.Fields(first)[none], fake)))
		},
		"open segment gone": func(t *testing.T, dir string) { remove(t, dir, plain22) },
		"flipped byte in a gzip file": func(t *testing.T, dir string) {
			raw := read(t, dir, gzip21)
			write(t, dir, gzip21, flip(raw, len(raw)/two))
		},
		"broken gzip header": func(t *testing.T, dir string) { write(t, dir, gzip21, []byte("not gzip")) },
		"flipped byte, compressed again": func(t *testing.T, dir string) {
			text := unzip(t, read(t, dir, gzip21))
			write(t, dir, gzip21, zip(t, flip(text, len(text)/two)))
		},
		"removed last line of a rotated segment": func(t *testing.T, dir string) {
			text := unzip(t, read(t, dir, gzip21))
			write(t, dir, gzip21, zip(t, text[:bytes.IndexByte(text, '\n')+one]))
		},
		"changed manifest": func(t *testing.T, dir string) {
			write(t, dir, meta21, bytes.Replace(read(t, dir, meta21), []byte(`"count":2`), []byte(`"count":3`), one))
		},
		"manifest is not JSON":      func(t *testing.T, dir string) { write(t, dir, meta21, []byte("{")) },
		"manifest gone":             func(t *testing.T, dir string) { remove(t, dir, meta21) },
		"gzip file gone":            func(t *testing.T, dir string) { remove(t, dir, gzip21) },
		"middle segment gone":       func(t *testing.T, dir string) { remove(t, dir, gzip21, meta21) },
		"oldest segment gone":       func(t *testing.T, dir string) { remove(t, dir, gzip20, meta20) },
		"plain file beside a gzip":  func(t *testing.T, dir string) { write(t, dir, plain21, nil) },
		"segment added at the end":  func(t *testing.T, dir string) { write(t, dir, segments+"/2026-12-23.jsonl", nil) },
		"two lines swapped, zipped": swapLines,
	}
}

func TestVerifyFindsTampering(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	for name, tamper := range tamperings() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, src)
			l := open(t, dir, ledger.Options{})
			if err := l.Verify(); err != nil {
				t.Fatal(err)
			}
			tamper(t, dir)
			if err := l.Verify(); !errors.Is(err, ledger.ErrBroken) {
				t.Errorf("Verify while open: %v", err)
			}
			closeLedger(t, l)
			again, err := ledger.Open(dir, ledger.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err := again.Verify(); !errors.Is(err, ledger.ErrBroken) {
				t.Errorf("Verify after reopen: %v", err)
			}
			closeLedger(t, again)
		})
	}
}

func swapLines(t *testing.T, dir string) {
	t.Helper()
	lines := strings.SplitAfter(string(unzip(t, read(t, dir, gzip21))), newline)
	write(t, dir, gzip21, zip(t, []byte(lines[one]+lines[none])))
}

func TestScanGoesOnBehindDamage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := threeDays(t, dir)
	text := unzip(t, read(t, dir, gzip21))
	write(t, dir, gzip21, zip(t, text[:bytes.IndexByte(text, '\n')+one]))
	wantNames(t, l, nameA, nameA, nameB, nameC, nameC)
	remove(t, dir, gzip21)
	wantNames(t, l, nameA, nameA, nameC, nameC)
	if got := damagesOf(t, l); len(got) != two || got[one].FirstSeq != three || got[one].LastSeq != three+one {
		t.Errorf("damages = %+v, want the whole segment in the last one", got)
	}
	stop := errors.New("stop")
	if err := l.Scan(none, func(model.Entry) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("Scan = %v, want the error of its caller", err)
	}
}

// Every line hashes right, but the content is not an entry, or not the next one.
func TestValidHashesOfWrongLines(t *testing.T) {
	t.Parallel()
	first, skipped := named(nameA), named(nameB)
	first.Seq, skipped.Seq = one, three
	good := line(t, "", first)
	hash := strings.Fields(good)[none]
	sum := sha256.Sum256([]byte(hash + newline + "{"))
	for name, c := range map[string]struct {
		raw   string
		names []string
	}{
		"skipped number": {good + line(t, hash, skipped), []string{nameA}},
		"not JSON":       {good + hex.EncodeToString(sum[:]) + " {" + newline, []string{nameA}},
		"no hash":        {good + "x" + newline, []string{nameA}},
		"wrong first":    {line(t, "", skipped), nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, dir, headFile, headJSON(farSeq, otherHash))
			write(t, dir, plain20, []byte(c.raw))
			got := wantDamaged(t, dir, c.names...)
			if got.File != plain20 || got.FirstSeq != uint64(len(c.names))+one || got.LastSeq != farSeq {
				t.Errorf("damage = %+v", got)
			}
			if string(read(t, dir, plain20)) != c.raw {
				t.Error("the damaged segment was changed")
			}
		})
	}
}

func TestOddFiles(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	closeLedger(t, threeDays(t, src))
	all, without := []string{nameA, nameA, nameB, nameB, nameC, nameC}, []string{nameA, nameA, nameC, nameC}
	for name, c := range map[string]struct {
		change func(dir string)
		names  []string
	}{
		"gzip without manifest":     {func(dir string) { remove(t, dir, meta20) }, all},
		"plain in the middle":       {func(dir string) { write(t, dir, plain21, nil); remove(t, dir, gzip21, meta21) }, without},
		"plain unlike its manifest": {func(dir string) { write(t, dir, plain21, []byte("x")) }, all},
		"manifest not JSON":         {func(dir string) { write(t, dir, meta20, []byte("{")) }, all},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := clone(t, src)
			c.change(dir)
			wantDamaged(t, dir, c.names...)
		})
	}
	write(t, src, segments+"/notes.jsonl", nil)
	wantChain(t, open(t, src, ledger.Options{}), all...)
}

func TestFailedDeleteIsRetried(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := open(t, dir, ledger.Options{Retention: day})
	add(t, l, start, nameA)
	add(t, l, start.Add(day), nameB)
	remove(t, dir, gzip20)
	if err := os.MkdirAll(filepath.Join(dir, gzip20, "blocker"), durable.DirMode); err != nil {
		t.Fatal(err)
	}
	now := start.Add(day + time.Hour)
	if _, err := l.Prune(now); err == nil {
		t.Fatal("Prune hid a failed delete")
	}
	if _, err := l.Append(start.Add(two*day), []model.Entry{named(nameC)}); err == nil {
		t.Fatal("rotated away the only segment that says what was pruned")
	}
	remove(t, dir, gzip20+"/blocker")
	add(t, l, start.Add(two*day), nameD)
	wantChain(t, l, nameB, nameD)
}
