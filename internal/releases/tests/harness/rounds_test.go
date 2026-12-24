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

	// The exporter waits 10 minutes for what a stopped discovery may still have to tell, or 1 minute after one that ended.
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

func create(ctx context.Context, client dynamic.ResourceInterface, kind schema.GroupVersionResource, name string) error {
	next, err := object(kind, name)
	if err != nil {
		return err
	}
	_, err = client.Create(ctx, next, metav1.CreateOptions{})
	return err
}

func (w *writer) write(ctx context.Context) error {
	kind := kinds()[w.random.below(len(kinds()))]
	client, name := w.env.Dynamic.Resource(kind).Namespace(shop), fmt.Sprintf("item-%d", w.random.below(poolSize))
	patch := func(body string, subresources ...string) error {
		w.written.Add(one)
		_, err := client.Patch(ctx, name, types.MergePatchType, []byte(body), metav1.PatchOptions{}, subresources...)
		return err
	}
	remove := func() error {
		w.written.Add(one)
		return client.Delete(ctx, name, metav1.DeleteOptions{})
	}
	count, choice := w.written.Load(), w.random.below(percent)
	now, err := client.Get(ctx, name, metav1.GetOptions{})
	runs := kind.Group == apps
	switch {
	case err != nil:
		w.written.Add(one)
		return create(ctx, client, kind, name)
	case choice < deletes:
		return remove()
	case choice < finalizers:
		if err := patch(`{"metadata":{"finalizers":["` + finalizer + `"]}}`); err != nil {
			return err
		}
		if err := remove(); err != nil {
			return err
		}
		return patch(`{"metadata":{"finalizers":null}}`)
	case choice < scales && runs:
		return patch(fmt.Sprintf(`{"spec":{"replicas":%d}}`, count), scale)
	case choice < statuses && runs:
		return patch(fmt.Sprintf(`{"status":{"replicas":%d}}`, count), status)
	case choice < updates:
		now.SetAnnotations(map[string]string{"example.com/turn": strconv.FormatInt(count, decimal)})
		w.written.Add(one)
		_, err = client.Update(ctx, now, metav1.UpdateOptions{})
		return err
	default:
		return patch(fmt.Sprintf(`{"metadata":{"annotations":{"example.com/note":"%d"}}}`, count))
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

// TestAuditedServer runs its two parts side by side, because the first has to wait 5 minutes for the exporter's verdicts.
func TestAuditedServer(t *testing.T) {
	t.Parallel()
	env := harness.StartAudited(t)
	env.CreateNamespace(shop)
	env.CreateNamespace(audited)
	env.CreatePod(audited, box)
	watched := newSuite(t, env)
	uid := watched.writeInsideAGap()
	truth := env.Watch(shop, kinds()...)
	restarted := newSuite(t, env.Install("restarts-value-key", "restarts-fingerprint-key"))
	t.Run("GapNamesItsWriter", func(t *testing.T) {
		t.Parallel()
		watched.T = t
		watched.gapNamesItsWriter(uid)
	})
	t.Run("WritesSurviveRestarts", func(t *testing.T) {
		t.Parallel()
		restarted.T = t
		restarted.writesSurviveRestarts(truth)
	})
}

func newSuite(t *testing.T, env *harness.Env) *suite {
	t.Helper()
	return &suite{T: t, env: env, valkey: env.Valkey(), exporter: env.Exporter(true), discovery: env.Discovery()}
}

// startAll waits for the first list of each kind: only then is a write one the watch has to show.
func (s *suite) startAll(namespace string) {
	s.Helper()
	s.valkey.Start(s.T)
	s.exporter.Start(s.T)
	s.discovery.Start(s.T)
	harness.Wait(s.T, "the first lists", func() bool {
		h := s.exporter.History(s.T, namespace)
		return !slices.ContainsFunc(kinds(), func(kind schema.GroupVersionResource) bool { return len(h.Watched(kind.Resource)) == none })
	})
}

func (s *suite) writesSurviveRestarts(truth *harness.Truth) {
	s.Helper()
	seed, rounds := setting(s.T, envSeed, time.Now().UnixNano()), setting(s.T, envRounds, shortRounds)
	s.Logf("replay with %s=%d %s=%d", envSeed, seed, envRounds, rounds)
	s.startAll(shop)
	w := &writer{env: s.env, random: &dice{name: "writes", seed: seed}, end: make(chan struct{}), done: make(chan error, one)}
	go w.run(s.Context())
	random := &dice{name: "stops", seed: seed}
	s.restart(w, stops(random, rounds), random)
	if rounds <= shortRounds {
		s.signOff(shop)
	}
	began := time.Now()
	harness.WaitUpTo(s.T, settleLimit, "the lists to be compared", func() bool { return len(s.exporter.Resume(s.T).Pending(shop)) == none })
	s.Logf("the last list was compared after %s more", time.Since(began).Round(time.Second))
	close(w.end)
	if err := <-w.done; err != nil {
		s.Fatal(err)
	}
	s.finish()

	changes, history := truth.Changes(s.T), s.exporter.History(s.T, shop)
	s.Logf("%d writes in the namespace, %d entries in the ledger", len(changes), len(history.Entries))
	for _, problem := range history.Compare(changes) {
		s.Error(problem)
	}
	checkComparison(s.T, history, changes)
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
// It saves the short version 10 minutes: the long one sends nothing and waits.
func (s *suite) signOff(namespace string) {
	s.Helper()
	var history *harness.History
	harness.Wait(s.T, "the lists of the last discovery", func() bool {
		history = s.exporter.History(s.T, namespace)
		return !slices.ContainsFunc(kinds(), func(kind schema.GroupVersionResource) bool {
			all := history.Watched(kind.Resource)
			return len(all) == none || startOf(s.T, all[len(all)-one]).Before(s.since)
		})
	})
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

// finish makes one last object of each kind, waits until all is in the ledger, and stops the exporter.
func (s *suite) finish() {
	s.Helper()
	for _, kind := range kinds() {
		client := s.env.Dynamic.Resource(kind).Namespace(shop)
		if err := create(s.Context(), client, kind, last); err != nil {
			s.Fatal(err)
		}
		made, err := client.Get(s.Context(), last, metav1.GetOptions{})
		if err != nil {
			s.Fatal(err)
		}
		harness.Wait(s.T, "the last of the "+kind.Resource, func() bool { return s.exporter.History(s.T, shop).Shows(string(made.GetUID())) })
	}
	s.drained()
	s.exporter.Stop(s.T, term)
}

func (s *suite) drained() {
	s.Helper()
	harness.Wait(s.T, "an empty stream", func() bool { return len(s.valkey.Entries(s.T)) == none })
}

// checkComparison proves that the comparison sees one write less and one gap too many.
func checkComparison(t *testing.T, history *harness.History, changes []harness.Change) {
	t.Helper()
	at := slices.IndexFunc(history.Entries, func(e harness.Entry) bool { return e.Type == "write" })
	if at < none {
		t.Fatal("the ledger holds no write")
	}
	write, entries := history.Entries[at].Record.Write, history.Entries
	history.Entries = slices.Delete(slices.Clone(entries), at, at+one)
	if problems := history.Compare(changes); len(problems) == none {
		t.Error("a write missing in the ledger was not found")
	}
	history.Entries = append(slices.Clone(entries), harness.Entry{Type: "gap", Gap: &harness.Gap{
		Kind: "changed-while-not-watched", UID: write.UID, From: write.Version, To: write.Version,
	}})
	if problems := history.Compare(changes); len(problems) != one {
		t.Errorf("one false gap gives the problems %q", problems)
	}
}
