package harness_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

const (
	envSeed   = "TELARK_HARNESS_SEED"
	envRounds = "TELARK_HARNESS_ROUNDS"
	// envWait set to 1 waits out a stopped discovery as in a cluster, instead of signing it off.
	envWait = "TELARK_HARNESS_WAIT"

	// services are all of them with both signals: the long version stops each one so, before one comes again.
	services    = 8
	shortRounds = 4
	pace        = 15 * time.Millisecond
	poolSize    = 8
	mostWrites  = 60
	decimal     = 10
	bits        = 64
	byteBits    = 8

	// Of 100 writes to an object that exists. The rest are patches.
	percent    = 100
	deletes    = 15
	finalizers = 20
	scales     = 40
	statuses   = 60
	updates    = 80

	// The exporter gives the API server 5 minutes to deliver before it judges a write, also after each start. It waits 10
	// minutes for what a stopped discovery may still have to tell.
	settleLimit = 15 * time.Minute
	last        = "last"
	finalizer   = "example.com/hold"
	status      = "status"
	scale       = "scale"
	apps        = "apps"
	v1          = "v1"
)

type stop struct {
	names  []string
	signal string
}

// writer changes objects of several kinds until it is stopped, in an order only its seed decides.
type writer struct {
	env     *harness.Env
	truth   *harness.Truth
	random  *dice
	written atomic.Int64
	end     chan struct{}
	done    chan error
}

// dice repeats its numbers for the same seed. Each name has a sequence of its own.
type dice struct {
	name       string
	seed, turn int64
}

func kinds() []schema.GroupVersionResource {
	return []schema.GroupVersionResource{
		{Group: apps, Version: v1, Resource: workloads}, {Group: apps, Version: v1, Resource: "statefulsets"},
		{Version: v1, Resource: configMaps}, {Version: v1, Resource: "services"},
		{Group: "batch", Version: v1, Resource: "cronjobs"}, {Group: "networking.k8s.io", Version: v1, Resource: "networkpolicies"},
	}
}

func body(resource string) string {
	const run = `"selector":{"matchLabels":{"app":"NAME"}},"template":{"metadata":{"labels":{"app":"NAME"}},
		"spec":{"containers":[{"name":"web","image":"web"}]}}`
	switch resource {
	case workloads:
		return `{"apiVersion":"apps/v1","kind":"Deployment","spec":{` + run + `}}`
	case "statefulsets":
		return `{"apiVersion":"apps/v1","kind":"StatefulSet","spec":{"serviceName":"NAME",` + run + `}}`
	case configMaps:
		return `{"apiVersion":"v1","kind":"ConfigMap","data":{"mode":"NAME"}}`
	case "services":
		return `{"apiVersion":"v1","kind":"Service","spec":{"clusterIP":"None","selector":{"app":"NAME"}}}`
	case "cronjobs":
		return `{"apiVersion":"batch/v1","kind":"CronJob","spec":{"schedule":"0 0 1 1 *","jobTemplate":{"spec":{"template":{"spec":{
			"restartPolicy":"Never","containers":[{"name":"web","image":"web"}]}}}}}}`
	default:
		return `{"apiVersion":"networking.k8s.io/v1","kind":"NetworkPolicy","spec":{"podSelector":{}}}`
	}
}

func object(kind schema.GroupVersionResource, name string) (*unstructured.Unstructured, error) {
	out := &unstructured.Unstructured{}
	err := out.UnmarshalJSON([]byte(strings.ReplaceAll(body(kind.Resource), "NAME", name)))
	out.SetName(name)
	return out, err
}

// below is the next number of the sequence the seed stands for.
func (d *dice) below(limit int) int {
	d.turn++
	sum := sha256.Sum256(fmt.Appendf(nil, "%s %d %d", d.name, d.seed, d.turn))
	return (int(sum[none])<<byteBits | int(sum[one])) % limit
}

func (w *writer) run(ctx context.Context) {
	tick := time.NewTicker(pace)
	defer tick.Stop()
	for {
		select {
		case <-w.end:
			w.done <- nil
			return
		case <-tick.C:
			if err := w.write(ctx); err != nil {
				w.done <- err
				return
			}
		}
	}
}

// user is who makes the next write.
func (w *writer) user() string {
	return []string{harness.AdminName, harness.WriterName}[w.random.below(len(w.env.Users))]
}

func (w *writer) client(kind schema.GroupVersionResource, user string) dynamic.ResourceInterface {
	return w.env.Users[user].Resource(kind).Namespace(shop)
}

func (w *writer) create(ctx context.Context, kind schema.GroupVersionResource, name string) (*unstructured.Unstructured, error) {
	next, err := object(kind, name)
	if err != nil {
		return nil, err
	}
	user := w.user()
	w.written.Add(one)
	made, err := w.client(kind, user).Create(ctx, next, metav1.CreateOptions{})
	if err == nil {
		w.truth.Wrote(made, harness.Hands{Author: user, Sure: true})
	}
	return made, err
}

func (w *writer) patch(ctx context.Context, kind schema.GroupVersionResource, name, body string, subresources ...string) error {
	user := w.user()
	w.written.Add(one)
	made, err := w.client(kind, user).Patch(ctx, name, types.MergePatchType, []byte(body), metav1.PatchOptions{}, subresources...)
	if err == nil {
		w.truth.Wrote(made, harness.Hands{Author: user})
	}
	return err
}

func (w *writer) update(ctx context.Context, kind schema.GroupVersionResource, next *unstructured.Unstructured) error {
	user := w.user()
	w.written.Add(one)
	made, err := w.client(kind, user).Update(ctx, next, metav1.UpdateOptions{})
	if err == nil {
		w.truth.Wrote(made, harness.Hands{Author: user, Sure: true})
	}
	return err
}

func (w *writer) remove(ctx context.Context, kind schema.GroupVersionResource, now *unstructured.Unstructured) error {
	user := w.user()
	w.truth.Deleted(now.GetUID(), harness.Hands{Author: user, Sure: true})
	w.written.Add(one)
	return w.client(kind, user).Delete(ctx, now.GetName(), metav1.DeleteOptions{})
}

// finalize deletes an object that a finalizer keeps, and then removes that: three writes, each by a user of its own.
func (w *writer) finalize(ctx context.Context, kind schema.GroupVersionResource, name string) error {
	if err := w.patch(ctx, kind, name, `{"metadata":{"finalizers":["`+finalizer+`"]}}`); err != nil {
		return err
	}
	asks, ends := w.user(), w.user()
	w.written.Add(one)
	if err := w.client(kind, asks).Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
		return err
	}
	kept, err := w.client(kind, asks).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	w.truth.Wrote(kept, harness.Hands{Author: asks})
	w.truth.Deleted(kept.GetUID(), harness.Hands{Author: ends, Requester: asks})
	w.written.Add(one)
	_, err = w.client(kind, ends).Patch(ctx, name, types.MergePatchType, []byte(`{"metadata":{"finalizers":null}}`), metav1.PatchOptions{})
	return err
}

func (w *writer) write(ctx context.Context) error {
	kind := kinds()[w.random.below(len(kinds()))]
	name := fmt.Sprintf("item-%d", w.random.below(poolSize))
	count, choice := w.written.Load()+one, w.random.below(percent)
	now, err := w.client(kind, harness.AdminName).Get(ctx, name, metav1.GetOptions{})
	runs := kind.Group == apps
	switch {
	case err != nil:
		_, err = w.create(ctx, kind, name)
		return err
	case choice < deletes:
		return w.remove(ctx, kind, now)
	case choice < finalizers:
		return w.finalize(ctx, kind, name)
	case choice < scales && runs:
		return w.patch(ctx, kind, name, fmt.Sprintf(`{"spec":{"replicas":%d}}`, count), scale)
	case choice < statuses && runs:
		return w.patch(ctx, kind, name, fmt.Sprintf(`{"status":{"replicas":%d}}`, count), status)
	case choice < updates:
		now.SetAnnotations(map[string]string{"example.com/turn": strconv.FormatInt(count, decimal)})
		return w.update(ctx, kind, now)
	default:
		return w.patch(ctx, kind, name, fmt.Sprintf(`{"metadata":{"annotations":{"example.com/note":"%d"}}}`, count))
	}
}

// more waits until some more writes were made, so that a stop comes at another moment each time.
func (w *writer) more(t *testing.T, random *dice) {
	t.Helper()
	until := w.written.Load() + int64(random.below(mostWrites))
	harness.Wait(t, "more writes", func() bool {
		select {
		case err := <-w.done:
			t.Fatalf("the writer stopped: %v", err)
		default:
		}
		return w.written.Load() >= until
	})
}

func setting(t *testing.T, name string, fallback int64) int64 {
	t.Helper()
	text := os.Getenv(name)
	if text == "" {
		return fallback
	}
	value, err := strconv.ParseInt(text, decimal, bits)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return value
}

func shuffle[T any](random *dice, all []T) {
	for i := len(all) - one; i > none; i-- {
		j := random.below(i + one)
		all[i], all[j] = all[j], all[i]
	}
}

// stops gives every service both signals before one comes again.
func stops(random *dice, rounds int64) []stop {
	var out []stop
	for int64(len(out)) < rounds {
		deck := make([]stop, none, services)
		for _, signal := range []string{term, kill} {
			deck = append(deck, stop{[]string{"discovery"}, signal}, stop{[]string{"exporter"}, signal},
				stop{[]string{"discovery", "exporter"}, signal}, stop{[]string{"valkey"}, signal})
		}
		shuffle(random, deck)
		out = append(out, deck...)
	}
	return out[:rounds]
}

// TestAuditedServer has one installation for both cases: the restarts also have to keep what the audit events told before.
func TestAuditedServer(t *testing.T) {
	t.Parallel()
	env := harness.StartAudited(t)
	env.CreateNamespace(shop)
	env.CreateNamespace(audited)
	env.CreatePod(audited, box)
	s := &suite{T: t, env: env, valkey: env.Valkey(), exporter: env.Exporter(true), discovery: env.Discovery()}
	s.valkey.Start(t)
	s.exporter.Start(t)
	s.discovery.Start(t)
	uid := s.writeInsideAGap()
	truth := env.Watch(shop, kinds()...)
	s.writesSurviveRestarts(truth)
	s.settle()
	s.exporter.Stop(t, term)

	s.gapNamesItsWriter(uid)
	changes, history := truth.Changes(t), s.exporter.History(t, shop)
	t.Logf("%d writes in the namespace, %d entries in the ledger", len(changes), len(history.Entries))
	problems := history.Compare(changes)
	for _, problem := range problems {
		t.Error(problem)
	}
	checkComparison(t, history, changes, len(problems))
}

// settle waits until everything is judged and each list is compared.
func (s *suite) settle() {
	s.Helper()
	stop := s.beat()
	defer stop()
	began, waited := time.Now(), ""
	harness.WaitUpTo(s.T, settleLimit, "a verdict on each write and the lists to be compared", func() bool {
		opens := s.exporter.Resume(s.T).Pending(shop)
		pending := make([]string, none, len(opens))
		for _, open := range opens {
			pending = append(pending, open.Resource)
		}
		if len(pending) > none {
			waited = fmt.Sprintf("the lists of %q took %s", pending, time.Since(began).Round(time.Second))
		}
		return len(pending) == none && len(s.verdicts()) == len(gapWrites()) && len(s.exporter.History(s.T, shop).Unjudged()) == none
	})
	s.Logf("all was judged after %s, %s", time.Since(began).Round(time.Second), waited)
}

// lists waits for the lists the running discovery makes first: only then is a write one the watch has to show.
func (s *suite) lists(namespace string) *harness.History {
	s.Helper()
	var history *harness.History
	harness.Wait(s.T, "the lists of the last discovery", func() bool {
		history = s.exporter.History(s.T, namespace)
		return !slices.ContainsFunc(kinds(), func(kind schema.GroupVersionResource) bool {
			all := history.Watched(kind.Resource)
			return len(all) == none || startOf(s.T, all[len(all)-one]).Before(s.since)
		})
	})
	return history
}

func (s *suite) writesSurviveRestarts(truth *harness.Truth) {
	s.Helper()
	seed, rounds := setting(s.T, envSeed, time.Now().UnixNano()), setting(s.T, envRounds, shortRounds)
	s.Logf("replay with %s=%d %s=%d", envSeed, seed, envRounds, rounds)
	s.lists(shop)
	w := &writer{
		env: s.env, truth: truth, random: &dice{name: "writes", seed: seed}, end: make(chan struct{}), done: make(chan error, one),
	}
	go w.run(s.Context())
	random := &dice{name: "stops", seed: seed}
	s.restart(w, stops(random, rounds), random)
	s.signOff(shop)
	close(w.end)
	if err := <-w.done; err != nil {
		s.Fatal(err)
	}
	s.finish(w)
}

func (s *suite) restart(w *writer, order []stop, random *dice) {
	s.Helper()
	all := map[string]interface {
		Start(t testing.TB)
		Stop(t testing.TB, signal string)
	}{"discovery": s.discovery, "exporter": s.exporter, "valkey": s.valkey}
	for _, next := range order {
		w.more(s.T, random)
		for _, name := range next.names {
			all[name].Stop(s.T, next.signal)
		}
		w.more(s.T, random)
		shuffle(random, next.names)
		for _, name := range next.names {
			if name == "discovery" {
				s.since = time.Now().Add(-time.Second)
			}
			all[name].Start(s.T)
		}
		s.Logf("%s %v: back after write %d", next.signal, next.names, w.written.Load())
	}
}

// signOff ends each stopped discovery with the record a namespace no longer watched gets, sent with the test's signing key.
// It saves 10 minutes, unless the real wait is asked for.
func (s *suite) signOff(namespace string) {
	s.Helper()
	history := s.lists(namespace)
	if setting(s.T, envWait, none) != none {
		return
	}
	stopped := map[string]bool{}
	for _, kind := range kinds() {
		all := history.Watched(kind.Resource)
		for _, producer := range all[:len(all)-one] {
			stopped[producer] = true
		}
	}
	harness.Wait(s.T, "the last records of the stopped ones", func() bool {
		return !slices.ContainsFunc(s.records(), func(rec releases.Record) bool { return stopped[rec.Producer] })
	})
	for _, at := range s.exporter.Resume(s.T).Producers {
		if !stopped[at.Producer] {
			continue
		}
		seq := at.Seq
		for _, stream := range at.Through {
			seq++
			s.send(&releases.Record{
				Kind: releases.KindClose, Producer: at.Producer, Seq: seq, At: at.At,
				Group: stream.Group, Resource: stream.Resource, Namespace: stream.Namespace,
			})
		}
	}
}

func (s *suite) send(rec *releases.Record) {
	s.Helper()
	entry, err := releases.Encode(s.env.Keys.Signing, *rec)
	if err != nil {
		s.Fatal(err)
	}
	add := &redis.XAddArgs{Stream: releases.Stream, Values: map[string]any{releases.FieldRec: entry}}
	if err := s.valkey.Client.XAdd(s.Context(), add).Err(); err != nil {
		s.Fatal(err)
	}
}

// finish makes one last object of each kind, and waits until all is in the ledger.
func (s *suite) finish(w *writer) {
	s.Helper()
	for _, kind := range kinds() {
		made, err := w.create(s.Context(), kind, last)
		if err != nil {
			s.Fatal(err)
		}
		harness.Wait(s.T, "the last of the "+kind.Resource, func() bool { return s.exporter.History(s.T, shop).Shows(string(made.GetUID())) })
	}
	s.drained()
}

func (s *suite) drained() {
	s.Helper()
	harness.Wait(s.T, "an empty stream", func() bool { return len(s.valkey.Entries(s.T)) == none })
}

// checkComparison proves that the comparison sees what it is for, each time with one change to the ledger of this run.
func checkComparison(t *testing.T, history *harness.History, changes []harness.Change, before int) {
	t.Helper()
	pick := func(hit func(*harness.Entry) bool) (int, harness.Entry) {
		at := slices.IndexFunc(history.Entries, func(e harness.Entry) bool { return hit(&e) })
		if at < none {
			t.Fatal("the ledger holds too little to check the comparison with")
		}
		return at, history.Entries[at]
	}
	check := func(what, want string, entries []harness.Entry, changes []harness.Change) {
		problems := (&harness.History{Entries: entries, Frames: history.Frames, Downs: history.Downs}).Compare(changes)
		if len(problems) <= before || !strings.Contains(strings.Join(problems, "\n"), want) {
			t.Errorf("%s gives the problems %q, want one more with %q", what, problems, want)
		}
	}
	at, write := pick(func(e *harness.Entry) bool { return e.Type == entryWrite })
	uid, version := write.Record.Write.UID, write.Record.Write.Version
	check("a hidden write", "not recorded", slices.Delete(slices.Clone(history.Entries), at, at+one), changes)
	check("a false gap", "told as missed", append(slices.Clone(history.Entries), harness.Entry{Type: "gap", Gap: &harness.Gap{
		Kind: objectGap, UID: uid, To: version,
	}}), changes)

	at, judged := pick(func(e *harness.Entry) bool {
		return e.Verdict != nil && e.Verdict.Author != "" && slices.ContainsFunc(changes, func(c harness.Change) bool {
			return e.Verdict.Row == fmt.Sprintf("%s@%d", c.UID, c.Version)
		})
	})
	wrong, entries := *judged.Verdict, slices.Clone(history.Entries)
	wrong.Author = map[string]string{harness.AdminName: harness.WriterName, harness.WriterName: harness.AdminName}[wrong.Author]
	entries[at].Verdict = &wrong
	check("a wrong author", "but the verdict is", entries, changes)

	at, list := pick(func(e *harness.Entry) bool { return e.Type == "stream" && e.Record.Kind == releases.KindOpen })
	_, away := pick(func(e *harness.Entry) bool {
		return e.Gap != nil && e.Gap.Kind == "restart" && e.Gap.Resource == list.Record.Resource
	})
	shown := *list.Record
	shown.Objects, entries = append(slices.Clone(shown.Objects), releases.Object{UID: "listed", Name: "listed"}), slices.Clone(history.Entries)
	entries[at].Record = &shown
	check("a missed delete", "no gap tells of this object", entries, append(slices.Clone(changes), harness.Change{
		Resource: shown.Resource, Name: "listed", UID: "listed", Event: releases.EventDeleted, At: away.Gap.End,
	}))
}
