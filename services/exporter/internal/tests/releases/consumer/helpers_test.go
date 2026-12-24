package consumer_test

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

const (
	signingKey = "0123456789abcdef0123456789abcdef"
	resource   = "configmaps"
	namespace  = "shop"
	elsewhere  = "elsewhere"
	object     = "cart"
	uid        = "u1"
	first      = "watch-0"
	second     = "watch-1"
	alice      = "alice"
	bob        = "bob"

	v10 = "10"
	v11 = "11"
	v12 = "12"
	v13 = "13"
	v14 = "14"

	none     = 0
	one      = 1
	two      = 2
	hours    = 6
	turns    = 100
	wantErr  = "error = %v, want %v"
	fileMode = 0o600
	dirMode  = 0o700
	noLimit  = 1 << 40

	ledgerDir  = "ledger"
	valuesDir  = "values"
	pairingDir = "pairing"
	keysDir    = "keys"
	mountedDir = "mounted"
	journal    = "pairing/journal"
	indexFile  = "pairing/pairing.json"
)

var (
	t0 = time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	// mountedKey stays the same when a test goes on with the files of another world.
	mountedKey = releases.NewKey()
)

func at(d time.Duration) time.Time { return t0.Add(d) }

// world is an exporter with its disk and its Valkey.
type world struct {
	t        *testing.T
	dir      string
	valkey   *miniredis.Miniredis
	client   *redis.Client
	ledger   *ledger.Ledger
	values   *values.Store
	consumer *consumer.Consumer
	cfg      consumer.Config
	seqs     map[string]uint64
	// used is what the ledger counts on top of its own size. It is asked before each append.
	used func() int64
	// command runs before each Valkey command, which its error replaces.
	command func(name string) error
}

func newWorld(t *testing.T, dir string) *world {
	t.Helper()
	w := &world{t: t, dir: dir, valkey: miniredis.RunT(t), seqs: map[string]uint64{},
		used: func() int64 { return none }, command: func(string) error { return nil }}
	w.client = redis.NewClient(&redis.Options{Addr: w.valkey.Addr(), MaxRetries: -1})
	w.client.AddHook(w)
	t.Cleanup(func() { w.must(w.client.Close()) })
	var err error
	w.values, err = values.Open(filepath.Join(dir, valuesDir))
	w.must(err)
	t.Cleanup(func() { w.must(w.values.Close()) })
	w.ledger, err = ledger.Open(filepath.Join(dir, ledgerDir), ledger.Options{MaxBytes: noLimit, Extra: func() int64 { return w.used() }})
	w.must(err)
	t.Cleanup(func() { w.must(w.ledger.Close()) })
	mounted := filepath.Join(dir, mountedDir)
	if _, err := os.Stat(mounted); err != nil {
		w.must(os.Mkdir(mounted, dirMode))
		w.mount(mountedKey)
	}
	keeper := keys.Open(t.Context(), keys.Config{Dir: filepath.Join(dir, keysDir), ValueKeyDir: mounted, SigningKey: signingKey})
	w.cfg = consumer.Config{Dir: filepath.Join(dir, pairingDir), Ledger: w.ledger, Values: w.values, Keys: keeper, Valkey: w.client,
		SigningKey: signingKey, Pairing: pairing.Defaults(true)}
	return w
}

func (w *world) mount(key string) {
	w.t.Helper()
	w.must(os.WriteFile(filepath.Join(w.dir, mountedDir, releases.KeyFileCurrent), []byte(key), fileMode))
}

// lose takes the value key away, and restore brings it back. The exporter has noticed once they return.
func (w *world) lose() {
	w.t.Helper()
	w.mount("")
	if err := w.cfg.Keys.Check(w.t.Context()); err == nil {
		w.t.Fatal("the missing key was not noticed")
	}
}

func (w *world) restore() {
	w.t.Helper()
	w.mount(mountedKey)
	w.must(w.cfg.Keys.Check(w.t.Context()))
}

func start(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, t.TempDir())
	w.open(t0)
	return w
}

func (w *world) open(now time.Time) {
	w.t.Helper()
	c, err := consumer.Open(w.cfg, now)
	w.must(err)
	w.consumer = c
	w.t.Cleanup(func() { w.must(c.Close()) })
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (*world) DialHook(next redis.DialHook) redis.DialHook { return next }

func (w *world) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if err := w.command(cmd.Name()); err != nil {
			cmd.SetErr(err)
			return err
		}
		return next(ctx, cmd)
	}
}

func (*world) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (w *world) add(entry string) {
	w.t.Helper()
	_, err := w.valkey.XAdd(releases.Stream, "*", []string{releases.FieldRec, entry})
	w.must(err)
}

func (w *world) send(producer string, rec releases.Record) {
	w.t.Helper()
	w.seqs[producer]++
	rec.Producer, rec.Seq = producer, w.seqs[producer]
	if rec.Kind != releases.KindScope && rec.Kind != releases.KindProgress {
		rec.Resource, rec.Namespace = resource, namespace
	}
	entry, err := releases.Encode(signingKey, rec)
	w.must(err)
	w.add(entry)
}

func (w *world) cycle(now time.Time) {
	w.t.Helper()
	w.must(w.consumer.Cycle(w.t.Context(), now))
}

func (w *world) pending() int {
	w.t.Helper()
	left, err := w.valkey.Stream(releases.Stream)
	if err != nil && w.valkey.Exists(releases.Stream) {
		w.t.Fatal(err)
	}
	return len(left)
}

// watched is a context that counts how often Take waited: a second time once the consumer has its events.
type watched struct {
	done  <-chan struct{}
	waits atomic.Int32
	ready chan struct{}
}

func (c *watched) Done() <-chan struct{} {
	if c.waits.Add(one) == one {
		close(c.ready)
	}
	return c.done
}

func (c *watched) Err() error {
	select {
	case <-c.done:
		return context.Canceled
	default:
		return nil
	}
}

func (*watched) Deadline() (time.Time, bool) { return time.Time{}, false }

func (*watched) Value(any) any { return nil }

func (c *watched) handed() bool { return c.waits.Load() > one }

// offer hands events over beside the test.
func (w *world) offer(events []model.Event) (*watched, chan error) {
	ctx, done := &watched{done: w.t.Context().Done(), ready: make(chan struct{})}, make(chan error, one)
	go func() { done <- w.consumer.Take(ctx, events) }()
	<-ctx.ready
	// Mostly the events then come in the same cycle as the records, which nothing here depends on.
	for range turns {
		runtime.Gosched()
	}
	return ctx, done
}

func (w *world) take(now time.Time, events ...model.Event) {
	w.t.Helper()
	_, done := w.offer(events)
	w.finish(now, done)
}

func (w *world) finish(now time.Time, done chan error) {
	w.t.Helper()
	for {
		w.cycle(now)
		select {
		case err := <-done:
			w.must(err)
			return
		default:
			runtime.Gosched()
		}
	}
}

func (w *world) entries() []model.Entry {
	w.t.Helper()
	var all []model.Entry
	w.must(w.ledger.Scan(none, func(entry model.Entry) error {
		all = append(all, entry)
		return nil
	}))
	return all
}

func (w *world) gaps(kind string) []model.Gap {
	w.t.Helper()
	var found []model.Gap
	for _, entry := range w.entries() {
		if entry.Gap != nil && entry.Gap.Kind == kind {
			found = append(found, *entry.Gap)
		}
	}
	return found
}

func (w *world) count(kind string) int {
	w.t.Helper()
	n := none
	for _, entry := range w.entries() {
		if entry.Type == kind {
			n++
		}
	}
	return n
}

// facts is what the ledger says in the end, whatever the order: what came in once each, and the last word on each row.
func (w *world) facts() []string {
	w.t.Helper()
	w.must(w.ledger.Verify())
	rows, counted, writes := map[string]string{}, map[string]int{}, map[uint64]*releases.Record{}
	var all []string
	for _, entry := range w.entries() {
		switch {
		case entry.Verdict != nil:
			rows[entry.Verdict.Row] = w.verdict(entry.Verdict, writes)
		case entry.Gap != nil && entry.Gap.Kind != model.GapDowntime:
			all = append(all, fmt.Sprintf("gap %+v", *entry.Gap))
		case entry.Count != nil:
			counted[entry.Count.UID+entry.Count.Author+entry.Count.Outcome] += entry.Count.Writes
		case entry.Record != nil:
			writes[entry.Seq] = entry.Record
			all = append(all, fmt.Sprintf("record %s %d", entry.Record.Producer, entry.Record.Seq))
		case entry.Event != nil:
			all = append(all, "event "+entry.Event.ID)
		case entry.Access != nil:
			all = append(all, "session "+entry.Access.ID+" "+entry.Access.User)
		case entry.Period != nil:
			p := entry.Period
			all = append(all, fmt.Sprintf("period %s %s exact %t ended %t", p.Key, p.State, p.Exact, !p.End.IsZero()))
		default:
		}
	}
	for _, row := range rows {
		all = append(all, row)
	}
	for key, n := range counted {
		all = append(all, fmt.Sprintf("counted %s %d", key, n))
	}
	slices.Sort(all)
	return all
}

func (w *world) verdict(v *model.Verdict, writes map[uint64]*releases.Record) string {
	w.t.Helper()
	if v.Write != none {
		if rec := writes[v.Write]; rec == nil || rec.Write == nil || rec.Write.UID+"@"+rec.Write.Version != v.Row {
			w.t.Errorf("the verdict on %s names entry %d, which is not that write", v.Row, v.Write)
		}
	}
	if v.Record != nil && !v.Record.Write.StatusOnly {
		w.t.Errorf("the verdict on %s repeats a write the ledger holds", v.Row)
	}
	return fmt.Sprintf("row %s %s %s %q %q %v %v", v.Row, v.Outcome, v.Basis, v.Author, v.Audit, v.Candidates, v.Notes)
}

func read(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files, disk := map[string][]byte{}, os.DirFS(dir)
	err := fs.WalkDir(disk, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[name], err = fs.ReadFile(disk, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func restored(t *testing.T, files map[string][]byte) string {
	t.Helper()
	if files == nil {
		t.Fatal("no copy of the disk was made")
	}
	dir := t.TempDir()
	for name, raw := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func scope() releases.Record {
	return releases.Record{Kind: releases.KindScope, At: t0, Scope: &releases.Scope{Resources: []string{resource}, Excluded: []string{elsewhere}}}
}

func listed() releases.Record {
	return releases.Record{Kind: releases.KindOpen, At: t0, Reason: releases.OpenStart, Last: true,
		Objects: []releases.Object{{Name: object, UID: uid, Version: v10}}}
}

func progress(when time.Time) releases.Record {
	return releases.Record{Kind: releases.KindProgress, At: when,
		Through: []releases.StreamPos{{Resource: resource, Namespace: namespace, Through: when}}}
}

func write(when time.Time, previous, version string) releases.Record {
	return releases.Record{Kind: releases.KindWrite, At: when, Write: &releases.Write{
		Name: object, UID: uid, Version: version, Previous: previous, Event: releases.EventModified,
	}}
}

// mountedID names the value key the exporter has.
func mountedID() string { return keyID(mountedKey) }

func keyID(text string) string {
	loaded, err := releases.LoadKeys(text, "", signingKey)
	if err != nil {
		panic(err)
	}
	return loaded.ID()
}

// valued gives a write a value, as the only other thing it says.
func valued(rec releases.Record) releases.Record {
	rec.Write.Changes = []releases.Change{{Path: "data.mode", Op: releases.OpAdd, New: secretHash}}
	rec.HashKeyID = "hk"
	rec.Values = []releases.Value{{Hash: secretHash, KeyID: mountedID(), Data: "sealed"}}
	return rec
}

func status(when time.Time, previous, version string) releases.Record {
	rec := write(when, previous, version)
	rec.Write.StatusOnly = true
	return rec
}

// patch is the request that replaced a version, received a moment before its write was seen.
func patch(when time.Time, user, old string) model.Event {
	return model.Event{ID: "patch-" + old, Input: model.InputWebhook, Verb: model.VerbPatch, Code: http.StatusOK, User: user,
		Resource: resource, Namespace: namespace, Name: object, Received: when.Add(-time.Second), Stage: when.Add(-time.Second),
		Policy: &model.Policy{Old: old, UID: uid}}
}

// session is one that closed at that time.
func session(id, user, ns string, closed time.Time) model.Event {
	return model.Event{ID: id, Input: model.InputWebhook, Verb: "get", Code: http.StatusSwitchingProtocols, User: user,
		Resource: model.ResourcePods, Subresource: model.SubExec, Namespace: ns, Name: "web", Container: "app",
		Received: closed.Add(-time.Minute), Stage: closed}
}

// beat is an event out of scope, which only tells how far the audit input has come.
func beat(when time.Time) model.Event {
	return model.Event{ID: "beat", Input: model.InputWebhook, Verb: model.VerbPatch, Code: http.StatusOK, User: bob,
		Resource: resource, Namespace: elsewhere, Name: object, Received: when, Stage: when}
}

func difference(got, want []string) string {
	var out []string
	for _, line := range got {
		if !slices.Contains(want, line) {
			out = append(out, "+ "+line)
		}
	}
	for _, line := range want {
		if !slices.Contains(got, line) {
			out = append(out, "- "+line)
		}
	}
	return strings.Join(out, "\n")
}
