package restore_test

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/restore"
)

const (
	resource  = "configmaps"
	namespace = "shop"
	name      = "cart"
	uid       = "u1"
	producer  = "watch-0"
	alice     = "alice"
	indexFile = "pairing.json"
	fileMode  = 0o600

	v10  = "10"
	v11  = "11"
	v12  = "12"
	none = 0
	one  = 1
	two  = 2
)

var t0 = time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)

// exporter does what the consumer does: entries first, then the place to go on from.
type exporter struct {
	t      *testing.T
	ledger *ledger.Ledger
	engine *pairing.Engine
	resume *pairing.Resume
	index  string
	seq    uint64
	told   []model.Entry
}

func start(t *testing.T) *exporter {
	t.Helper()
	dir := t.TempDir()
	l, err := ledger.Open(dir, ledger.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	x := &exporter{t: t, ledger: l, engine: pairing.New(pairing.Defaults(true), t0), index: filepath.Join(dir, "index")}
	x.record(&releases.Record{Kind: releases.KindOpen, At: t0, Reason: releases.OpenStart, Last: true,
		Objects: []releases.Object{{Name: name, UID: uid, Version: v10}}})
	return x
}

func (x *exporter) append(entries ...model.Entry) uint64 {
	x.t.Helper()
	if _, err := x.ledger.Append(t0, entries); err != nil {
		x.t.Fatal(err)
	}
	head, _ := x.ledger.Head()
	return head
}

func (x *exporter) record(rec *releases.Record) {
	x.t.Helper()
	x.seq++
	rec.Producer, rec.Seq, rec.Resource, rec.Namespace = producer, x.seq, resource, namespace
	if rec.Kind == releases.KindProgress {
		rec.Through = []releases.StreamPos{{Resource: resource, Namespace: namespace, Through: rec.At}}
		x.engine.Record(rec, none)
		return
	}
	x.engine.Record(rec, x.append(model.Entry{Type: model.EntryWrite, Record: rec}))
}

func (x *exporter) write(previous, version string, at time.Time) {
	x.t.Helper()
	x.record(&releases.Record{Kind: releases.KindWrite, At: at, Write: &releases.Write{
		Name: name, UID: uid, Version: version, Previous: previous, Event: releases.EventModified,
	}})
}

func (x *exporter) run(from time.Time, d time.Duration) {
	x.t.Helper()
	for now := from; now.Before(from.Add(d)); now = now.Add(time.Minute) {
		x.engine.Event(&model.Event{ID: "beat", Input: model.InputWebhook, Received: now, Stage: now}, false)
		x.record(&releases.Record{Kind: releases.KindProgress, At: now})
		out := x.engine.Tick(now)
		x.told = append(x.told, out...)
		x.resume = x.engine.Resume(x.append(out...))
	}
}

func (x *exporter) restart(now time.Time) {
	x.t.Helper()
	e, err := restore.Engine(x.ledger, x.index, pairing.Defaults(true), x.resume, pairing.Journal{}, now)
	if err != nil {
		x.t.Fatal(err)
	}
	x.engine = e
}

func (x *exporter) outcomes(row string) []string {
	var out []string
	for _, entry := range x.told {
		if entry.Verdict != nil && entry.Verdict.Row == row {
			out = append(out, entry.Verdict.Outcome)
		}
	}
	return out
}

func patch(at time.Time, old, input string) *model.Event {
	return &model.Event{ID: "a" + old, Input: input, Verb: model.VerbPatch, Code: http.StatusOK, User: alice,
		Resource: resource, Namespace: namespace, Name: name, Received: at, Stage: at, Policy: &model.Policy{Old: old, UID: uid}}
}

func (x *exporter) save() {
	x.t.Helper()
	if err := restore.SaveIndex(x.ledger, x.index, x.resume.Floor); err != nil {
		x.t.Fatal(err)
	}
}

// Whatever became of the index file, the engine knows the version written long ago, and tells nothing again.
func TestIndexFile(t *testing.T) {
	change := func(edit func(raw []byte) []byte) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()
			raw, err := os.ReadFile(filepath.Clean(path))
			if err == nil {
				err = os.WriteFile(path, edit(raw), fileMode)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, damage := range map[string]func(*testing.T, string){
		"whole":   func(*testing.T, string) {},
		"missing": func(t *testing.T, path string) { t.Helper(); remove(t, path) },
		"torn":    change(func(raw []byte) []byte { return raw[:len(raw)/2] }),
		"changed": change(func(raw []byte) []byte { return bytes.Replace(raw, []byte(`"v":"11"`), []byte(`"v":"99"`), 1) }),
		"empty":   change(func([]byte) []byte { return nil }),
	} {
		t.Run(name, func(t *testing.T) {
			x := start(t)
			x.write(v10, v11, t0.Add(time.Minute))
			x.engine.Event(patch(t0.Add(time.Minute), v10, model.InputWebhook), false)
			x.run(t0, 12*time.Hour)
			x.save()
			damage(t, filepath.Join(x.index, indexFile))
			later := t0.Add(12 * time.Hour)
			x.restart(later)
			x.write(v11, v12, later)
			x.engine.Event(patch(later, v11, model.InputWebhook), false)
			x.run(later, time.Hour)
			for _, row := range []string{"u1@11", "u1@12"} {
				if got := x.outcomes(row); len(got) != 1 {
					t.Errorf("row %s: outcomes = %v, want one", row, got)
				}
			}
			if len(x.told) != two {
				t.Errorf("entries = %+v, want the two verdicts", x.told)
			}
		})
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// An index made for another ledger does not go with this one, for a restart and for the next index alike.
func TestIndexOfAnotherLedger(t *testing.T) {
	x, foreign := start(t), start(t)
	for _, e := range []*exporter{x, foreign} {
		e.write(v10, v11, t0.Add(time.Minute))
	}
	foreign.write(v11, v12, t0.Add(two*time.Minute))
	x.run(t0, 12*time.Hour)
	foreign.run(t0, 12*time.Hour)
	foreign.index = x.index
	foreign.save()
	raw, err := os.ReadFile(filepath.Join(x.index, indexFile))
	if err != nil {
		t.Fatal(err)
	}
	later := t0.Add(12 * time.Hour)
	x.restart(later)
	x.write(v11, v12, later)
	x.run(later, 12*time.Hour)
	x.save()
	if got, err := os.ReadFile(filepath.Join(x.index, indexFile)); err != nil || bytes.Equal(got, raw) {
		t.Errorf("the index is still the foreign one, %v", err)
	}
	x.restart(later.Add(12 * time.Hour))
	x.run(later.Add(12*time.Hour), time.Hour)
	if got := len(x.told); got != two {
		t.Errorf("entries = %+v, want one verdict for each write", x.told)
	}
}

// The second index goes on from the first, and one with nothing new is left as it is.
func TestIndexGoesOn(t *testing.T) {
	x := start(t)
	path := filepath.Join(x.index, indexFile)
	x.run(t0, time.Minute)
	x.save()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an index of nothing was written: %v", err)
	}
	var last []byte
	for i, version := range []string{v11, v12} {
		from := t0.Add(time.Duration(i) * 12 * time.Hour)
		x.write([]string{v10, v11}[i], version, from.Add(time.Minute))
		x.run(from, 12*time.Hour)
		x.save()
		raw, err := os.ReadFile(filepath.Clean(path))
		if err != nil || bytes.Equal(raw, last) || !bytes.Contains(raw, []byte(`"v":"`+version+`"`)) {
			t.Fatalf("index = %s, %v, want version %s", raw, err, version)
		}
		last = raw
		x.save()
		if again, err := os.ReadFile(filepath.Clean(path)); err != nil || !bytes.Equal(again, raw) {
			t.Errorf("the index changed with nothing new: %v", err)
		}
	}
}

func TestAmendFromTheLedger(t *testing.T) {
	x := start(t)
	x.write(v10, v11, t0.Add(two*time.Minute))
	x.run(t0, 12*time.Hour)
	late := []*model.Event{patch(t0.Add(two*time.Minute), v10, model.InputFile)}
	now := t0.Add(24 * time.Hour)
	for i, want := range []int{one, none} {
		out, err := restore.Amend(x.ledger, pairing.Defaults(true), pairing.Journal{}, late, now)
		if err != nil || len(out) != want {
			t.Fatalf("import %d: entries = %+v, %v, want %d", i, out, err, want)
		}
		if want == one && (out[none].Type != model.EntryAmend || out[none].Verdict.Author != alice || out[none].Verdict.Cause != model.CauseFile) {
			t.Errorf("entry = %+v, want an amend that names alice", out[none].Verdict)
		}
		x.append(out...)
	}
	if out, err := restore.Amend(x.ledger, pairing.Defaults(true), pairing.Journal{}, nil, now); err != nil || out != nil {
		t.Errorf("no events: entries = %+v, %v, want none", out, err)
	}
}

func TestClosedLedgerIsAnError(t *testing.T) {
	x := start(t)
	x.run(t0, 12*time.Hour)
	x.save()
	x.append(model.Entry{Type: model.EntryInput}, model.Entry{Type: model.EntryInput})
	if err := x.ledger.Close(); err != nil {
		t.Fatal(err)
	}
	_, engineErr := restore.Engine(x.ledger, x.index, pairing.Defaults(true), x.resume, pairing.Journal{}, t0)
	_, amendErr := restore.Amend(x.ledger, pairing.Defaults(true), pairing.Journal{}, []*model.Event{patch(t0, v10, model.InputFile)}, t0)
	saveErr := restore.SaveIndex(x.ledger, x.index, x.resume.Floor+3)
	for call, err := range map[string]error{"Engine": engineErr, "Amend": amendErr, "SaveIndex": saveErr} {
		if !errors.Is(err, ledger.ErrClosed) {
			t.Errorf("%s: %v, want %v", call, err, ledger.ErrClosed)
		}
	}
}

func TestIndexThatCannotBeWritten(t *testing.T) {
	x := start(t)
	x.run(t0, 12*time.Hour)
	if err := os.WriteFile(x.index, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := restore.SaveIndex(x.ledger, x.index, x.resume.Floor); err == nil {
		t.Error("no error for an index directory that is a file")
	}
}
