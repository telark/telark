package recorder

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/redis/go-redis/v9"
	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

// overflow writes more than the queue holds while nothing can be sent, and returns the last version written.
func (r *rig) overflow(from int) string {
	r.t.Helper()
	r.to.fails = true
	// Names in a list stay readable, where a map key would be cut down to its hash.
	bulk := make([]any, releases.MaxFieldPaths)
	for i := range bulk {
		bulk[i] = map[string]any{"name": fmt.Sprintf("%0220d", i)}
	}
	last := ""
	for i := range two * releases.MaxQueueBytes / releases.MaxRecordBytes {
		last = strconv.Itoa(i + one)
		next := object("big", last)
		next.SetAPIVersion("v1")
		next.SetKind("Pod")
		// Every other version has the bulk, so each event carries all of it.
		if i%two == none {
			next.Object["spec"] = map[string]any{"containers": bulk}
		}
		r.Event(shop, watch.Modified, next, at(from+i))
	}
	for i := range small {
		r.Event(shop, watch.Modified, object("small", strconv.Itoa(i)), at(from+smallAt))
	}
	r.Flush(r.t.Context(), &r.to)
	if len(r.to.entries) != none {
		r.t.Fatal("a failed send counts as sent")
	}
	return last
}

// recover sends what was kept and returns what is told after it.
func (r *rig) recover() (kept, told []releases.Record) {
	r.t.Helper()
	r.to.fails = false
	r.Flush(r.t.Context(), &r.to)
	entries := r.to.entries
	recs := r.take()
	at := slices.IndexFunc(recs, func(rec releases.Record) bool { return rec.Kind == releases.KindLoss })
	if at < one {
		r.t.Fatalf("no loss told among %d records", len(recs))
	}
	size := len(strings.Join(entries[:at], ""))
	if size > releases.MaxQueueBytes || size < releases.MaxQueueBytes*nine/ten {
		r.t.Errorf("the queue held %d bytes, its limit is %d", size, releases.MaxQueueBytes)
	}
	return recs[:at], recs[at:]
}

func lines(recs []releases.Record) string {
	out := make([]string, none, len(recs))
	for i := range recs {
		out = append(out, line(&recs[i]))
	}
	return strings.Join(out, "\n")
}

// While nothing can be sent the queue fills to its limit and no further. Once it moves again the exporter hears how
// much is missing and since when, what is watched, and where each stream stands that lost a record.
func TestOverflowIsBoundedAndTold(t *testing.T) {
	r := scoped(t)
	r.Policy(releases.Policy{Name: "pairing", Present: true}, at(one))
	r.Listed(shop, nil, v1, at(one))
	_ = r.take()
	last := r.overflow(ten)
	kept, told := r.recover()
	loss := told[none]
	if all := uint64(len(kept)) + loss.Lost; loss.Seq != kept[none].Seq+all {
		t.Errorf("loss of %d told as record %d after %d records from %d on", loss.Lost, loss.Seq, len(kept), kept[0].Seq)
	}
	since := int(loss.Since.Sub(start).Seconds())
	want := fmt.Sprintf("loss since %d\nscope\npolicy\nopen shop/deployments.apps lost-records since %d big@%s small@%d",
		since, since, last, small-one)
	if got := lines(told); got != want {
		t.Errorf("told\n%s\nwant\n%s", got, want)
	}
	r.Event(shop, watch.Modified, object("big", "9999"), at(lastAt))
	r.is(fmt.Sprintf("write shop/deployments.apps MODIFIED big %s>9999", last))
}

func long(prefix string, count int) []*unstructured.Unstructured {
	out := make([]*unstructured.Unstructured, none, count)
	for i := range count {
		out = append(out, object(fmt.Sprintf("%s-%0240d", prefix, i), v1))
	}
	return out
}

// A lost close would keep the exporter waiting for the stream, and a lost relist or first list would hide its gap
// if the stream opened again from the time of the loss.
func TestLostOpenAndCloseAreMadeUpFor(t *testing.T) {
	r := scoped(t)
	// The long name makes the close larger than the room any smaller record left.
	gone := kinformers.Stream{Resource: config.Resource, Namespace: strings.Repeat("g", smallAt)}
	r.Listed(shop, nil, v1, at(one))
	r.Listed(gone, nil, v1, at(two))
	r.Listed(config, nil, v1, at(three))
	_ = r.take()
	r.overflow(ten)
	r.Listed(config, long("c", small), "9", at(relistAt))
	r.StopNamespace(gone.Namespace, at(stopAt))
	fresh := kinformers.Stream{Resource: config.Resource, Namespace: "fresh"}
	r.Listed(fresh, long("f", small), "9", at(freshAt))
	_, told := r.recover()
	got := map[string]string{}
	for _, rec := range told {
		if rec.Kind == releases.KindOpen || rec.Kind == releases.KindClose {
			rec.Objects = nil
			got[rec.Namespace+"/"+rec.Resource] = line(&rec)
			if rec.Kind == releases.KindClose && !rec.At.Equal(at(stopAt)) {
				t.Errorf("closed at %s, want when it was", rec.At)
			}
		}
	}
	for stream, want := range map[string]string{
		"shop/configmaps": "open shop/configmaps relist since 3", "fresh/configmaps": "open fresh/configmaps start",
		gone.Namespace + "/configmaps": "close " + gone.Namespace + "/configmaps since 700",
	} {
		if got[stream] != want {
			t.Errorf("told %q, want %q", got[stream], want)
		}
	}
}

// Streams whose lists together exceed the queue start over one by one; at once they would be lost again, for good.
func TestManyLostStreamsComeBack(t *testing.T) {
	r := scoped(t)
	r.to.fails = true
	list := make([]*unstructured.Unstructured, none, ten*small)
	for i := range cap(list) {
		list = append(list, object(fmt.Sprintf("%0250d", i), v1))
	}
	const streams = 24
	for i := range streams {
		r.Listed(kinformers.Stream{Resource: config.Resource, Namespace: fmt.Sprintf("ns-%02d", i)}, list, v1, at(one))
	}
	r.to.fails = false
	open := map[string]int{}
	for _, rec := range r.take() {
		if rec.Kind == releases.KindOpen && rec.Last && rec.Reason == releases.OpenStart {
			open[rec.Namespace]++
		}
	}
	if len(open) != streams {
		t.Errorf("%d of %d streams came back", len(open), streams)
	}
}

const (
	small    = 200
	smallAt  = 550
	relistAt = 600
	stopAt   = 700
	freshAt  = 800
	lastAt   = 900
)

type gate struct {
	mu      sync.Mutex
	entries int
	calls   int
	err     error
	hold    bool
	epoch   string
}

func (g *gate) Send(ctx context.Context, entries []string) error {
	g.mu.Lock()
	hold, err := g.hold, g.err
	g.calls++
	if err == nil && !hold {
		g.entries += len(entries)
	}
	g.mu.Unlock()
	if hold {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (g *gate) set(err error, hold bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.err, g.hold = err, hold
}

func (g *gate) Epoch(context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.epoch == "" {
		return "", errDown
	}
	return g.epoch, nil
}

func (g *gate) publish(epoch string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.epoch = epoch
}

func (g *gate) sent() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.entries
}

// Run sends at once, tries again on its own, reports progress in silence, and a send that hangs holds up neither the
// informers nor the end. The bubble fails on a goroutine left behind.
func TestRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		ctx, cancel := context.WithCancel(t.Context())
		to := &gate{}
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx, to)
		}()
		step := func(what string, want int) {
			t.Helper()
			synctest.Wait()
			if got := to.sent(); got != want {
				t.Fatalf("%s: %d records sent, want %d", what, got, want)
			}
		}
		r.Scope(scope, time.Now())
		step("scope", 1)
		to.set(errDown, false)
		r.Listed(shop, nil, v1, time.Now())
		step("while down", 1)
		to.set(nil, false)
		time.Sleep(5 * time.Second)
		step("tried again", 2)
		time.Sleep(releases.ProgressInterval)
		step("progress", 3)
		to.set(nil, true)
		r.Event(shop, watch.Added, object("a", "2"), time.Now())
		synctest.Wait()
		for i := range smallAt {
			r.Event(shop, watch.Modified, object("a", strconv.Itoa(i+three)), time.Now())
		}
		step("while a send hangs", 3)
		cancel()
		<-done
	})
}

type batches struct {
	outbox

	sent [][]string
}

func (b *batches) Send(ctx context.Context, entries []string) error {
	b.sent = append(b.sent, entries)
	return b.outbox.Send(ctx, entries)
}

func TestABatchIsLimitedInBytes(t *testing.T) {
	const limit = 1 << 20
	r := scoped(t)
	for i := range eight {
		at := kinformers.Stream{Resource: config.Resource, Namespace: strconv.Itoa(i)}
		r.Listed(at, long(nameA, ten*small), v1, start)
	}
	to := &batches{}
	r.Flush(t.Context(), to)
	for i, batch := range to.sent {
		size := len(strings.Join(batch, ""))
		if size > limit {
			t.Errorf("batch %d holds %d bytes", i, size)
		}
		if next := i + one; next < len(to.sent) && size+len(to.sent[next][none]) <= limit {
			t.Errorf("batch %d ends at %d bytes with room for more", i, size)
		}
	}
	r.to.entries = to.entries
	recs := r.take()
	if want := eight * ten * small / releases.BaselineChunk; len(recs) != want {
		t.Errorf("%d records sent, want %d", len(recs), want)
	}
	for i := range recs {
		if want := uint64(i + two); recs[i].Seq != want {
			t.Fatalf("record %d sent in place of %d", recs[i].Seq, want)
		}
	}
}

type impatient struct {
	outbox

	cancel context.CancelFunc
	calls  int
}

func (i *impatient) Send(ctx context.Context, entries []string) error {
	if i.calls++; i.calls == ten {
		i.cancel()
	}
	return i.outbox.Send(ctx, entries)
}

func logged(t *testing.T, run func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = stdout }()
	run()
	out, err := os.ReadFile(file.Name())
	if err := errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A record over the size limit would be refused again each time it is announced. Its number stays missing.
func TestARefusedRecordIsNotAnnouncedAgain(t *testing.T) {
	huge := strings.Repeat("n", releases.MaxRecordBytes)
	const last = "write shop/deployments.apps ADDED a >3"
	cases := map[string]struct {
		refused func(r *rig)
		want    []string
	}{
		releases.KindScope:  {func(r *rig) { r.Scope(releases.Scope{Excluded: []string{huge}}, at(two)) }, []string{last}},
		releases.KindPolicy: {func(r *rig) { r.Policy(releases.Policy{Name: huge}, at(two)) }, []string{last}},
		releases.KindOpen: {func(r *rig) {
			r.Listed(config, []*unstructured.Unstructured{object(huge, v1)}, v1, at(two))
		}, []string{last}},
		releases.KindWrite: {func(r *rig) {
			r.apps = []string{huge}
			r.Event(shop, watch.Added, object(nameS, v2), at(two))
			r.apps = nil
		}, []string{last, "loss since 2", "scope", "open shop/deployments.apps lost-records since 2 a@3 s@2"}},
	}
	for kind, tc := range cases {
		t.Run(kind, func(t *testing.T) {
			r := scoped(t)
			r.Listed(shop, nil, v1, at(one))
			_ = r.take()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			to := &impatient{cancel: cancel}
			out := logged(t, func() {
				tc.refused(r)
				r.Event(shop, watch.Added, object(nameA, v3), at(three))
				r.Flush(ctx, to)
			})
			if ctx.Err() != nil {
				t.Fatal("the same record is announced without end")
			}
			r.to.entries = to.entries
			if recs := r.is(tc.want...); recs[none].Seq != four {
				t.Errorf("the write has number %d, want 4 after the hole", recs[none].Seq)
			}
			limit := fmt.Sprintf("bytes, limit %d", releases.MaxRecordBytes)
			if strings.Count(out, "The "+kind+" record") != one || !strings.Contains(out, limit) || strings.Contains(out, huge) {
				t.Errorf("logged %.300q, want one line with the limit and no name", out)
			}
		})
	}
}

// The CRD takes 200 excluded namespaces of 63 characters, and discovery adds its own.
func TestTheLargestScopeIsSentOnce(t *testing.T) {
	r := newRig(t)
	largest := releases.Scope{Resources: scope.Resources}
	for i := range small + one {
		largest.Excluded = append(largest.Excluded, fmt.Sprintf("%063d", i))
	}
	r.Scope(largest, at(none))
	if recs := r.is("scope"); !reflect.DeepEqual(*recs[none].Scope, largest) {
		t.Errorf("read %d excluded namespaces, want %d", len(recs[none].Scope.Excluded), len(largest.Excluded))
	}
	r.is()
}

func valkey(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -one})
	t.Cleanup(func() { _ = client.Close() })
	return mr, client
}

func TestValkey(t *testing.T) {
	_, client := valkey(t)
	to := recorder.NewValkey(client)
	for _, batch := range [][]string{{"a", "b"}, {"c"}} {
		if err := to.Send(t.Context(), batch); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := client.XRange(t.Context(), releases.Stream, "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	got := make([]any, none, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Values[releases.FieldRec])
	}
	if !slices.Equal(got, []any{"a", "b", "c"}) {
		t.Errorf("stream holds %q", got)
	}
}

type unanswered struct{ redis.Hook }

func (unanswered) DialHook(next redis.DialHook) redis.DialHook          { return next }
func (unanswered) ProcessHook(next redis.ProcessHook) redis.ProcessHook { return next }

func (unanswered) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		return errors.Join(next(ctx, cmds), os.ErrDeadlineExceeded)
	}
}

// A send that times out may still be stored. It is repeated as it was, so the exporter knows it by its number.
func TestAStoredSendWithoutAnAnswerIsRepeated(t *testing.T) {
	mr, client := valkey(t)
	deaf := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -one})
	t.Cleanup(func() { _ = deaf.Close() })
	deaf.AddHook(unanswered{})
	r := scoped(t)
	r.Listed(shop, nil, v1, at(one))
	r.Flush(t.Context(), recorder.NewValkey(deaf))
	r.Event(shop, watch.Added, object(nameA, v2), at(two))
	r.Flush(t.Context(), recorder.NewValkey(client))
	stored, err := client.XRange(t.Context(), releases.Stream, "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range stored {
		r.to.entries = append(r.to.entries, fmt.Sprint(entry.Values[releases.FieldRec]))
	}
	recs := r.is("open shop/deployments.apps start", "open shop/deployments.apps start",
		"write shop/deployments.apps ADDED a >2")
	if first, again, next := recs[none].Seq, recs[one].Seq, recs[two].Seq; again != first || next != first+one {
		t.Errorf("records numbered %d, %d and %d, want the first one twice and no hole", first, again, next)
	}
}

func TestValkeyRefusesInsteadOfDropping(t *testing.T) {
	mr, client := valkey(t)
	to := recorder.NewValkey(client)
	// Filled in memory: in one send, the client's read timeout would have to cover every one of these entries.
	for range releases.StreamMaxLen {
		if _, err := mr.XAdd(releases.Stream, "*", []string{releases.FieldRec, ""}); err != nil {
			t.Fatal(err)
		}
	}
	if err := to.Send(t.Context(), []string{"x"}); !errors.Is(err, recorder.ErrStreamFull) {
		t.Errorf("full stream: %v, want %v", err, recorder.ErrStreamFull)
	}
	if n := client.XLen(t.Context(), releases.Stream).Val(); n != releases.StreamMaxLen {
		t.Errorf("stream holds %d entries: a full one dropped or took some", n)
	}
	_ = client.Del(t.Context(), releases.Stream)
	if err := to.Send(t.Context(), []string{"x"}); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []string{"XLEN", "MEMORY", "EXEC"} {
		mr.Server().SetPreHook(func(c *server.Peer, cmd string, _ ...string) bool {
			if cmd == refused {
				c.WriteError("LOADING")
			}
			return cmd == refused
		})
		if err := to.Send(t.Context(), []string{"x"}); err == nil || errors.Is(err, recorder.ErrStreamFull) {
			t.Errorf("%s refused: %v", refused, err)
		}
	}
}
