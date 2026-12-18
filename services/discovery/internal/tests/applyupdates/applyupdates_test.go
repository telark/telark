package applyupdates

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	appresource "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/internal/rest/response"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/applyupdates"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const (
	signingKey = "test-events-signing-key"
	shop       = "shop"
	cart       = "cart"
	marker     = "apps:applied:" + shop
	revision   = "revision"
	replica    = "discovery-1"
	deadOne    = "discovery-0"
	tick       = 10 * time.Millisecond
	idle       = 60 * time.Millisecond
	waitFor    = 10 * time.Second
	farID      = "99999999999999-0"
	expiredID  = "1-1"
	perApp     = 100
	page       = 1000
	pendingMsg = "pending"
	callsMsg   = "calls"
	applyMsg   = "the update to apply"
	none       = 0
	one        = 1
	twice      = 2
)

type call struct {
	name     string
	created  bool
	revision any
}

// answer decides the nth call, from 1.
type fakeClient struct {
	mu     sync.Mutex
	calls  []call
	answer func(n int, c call) *response.GenericResponse
}

func (f *fakeClient) record(c call) *response.GenericResponse {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	n := len(f.calls)
	f.mu.Unlock()
	return f.answer(n, c)
}

func (f *fakeClient) PatchApplicationByName(name string, body map[string]any) *response.GenericResponse {
	patched := call{name: name}
	if spec, ok := body[constants.K8sObjectFieldSpec].(map[string]any); ok {
		patched.revision = spec[revision]
	}
	return f.record(patched)
}

func (f *fakeClient) CreateApplication(app *appresource.Application) *response.GenericResponse {
	return f.record(call{name: app.Name, created: true})
}

func (f *fakeClient) seen() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

func status(code int) *response.GenericResponse { return &response.GenericResponse{Status: code} }

func statuses(codes ...int) func(int, call) *response.GenericResponse {
	return func(n int, _ call) *response.GenericResponse { return status(codes[min(n, len(codes))-one]) }
}

type env struct {
	mr     *miniredis.Miniredis
	rdb    *redis.Client
	client *fakeClient
}

func newEnv(t *testing.T, answer func(int, call) *response.GenericResponse) env {
	t.Helper()
	t.Setenv(dataconstants.EnvEventsSigningKey, signingKey)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	return env{mr: mr, rdb: rdb, client: &fakeClient{answer: answer}}
}

func (e env) start(t *testing.T, minIdle, retryDelay time.Duration) func() {
	t.Helper()
	service := applyupdates.NewService(e.rdb, e.client, replica, applyupdates.Settings{
		Workers: 4, Poll: tick, Reclaim: tick, MinIdle: minIdle, RetryDelay: retryDelay,
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.Run(ctx)
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitFor):
			t.Error("the service still runs after cancel")
		}
	}
	t.Cleanup(stop)
	return stop
}

func sign(t *testing.T, payload string) string {
	t.Helper()
	entry, ok := xauthz.SignRedisEntry(signingKey, appresource.UpdatesStream, payload)
	testutil.Equal(t, "signed", ok, true)
	return entry
}

func update(t *testing.T, name string, spec map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(appresource.UpdateEvent{Name: name, Spec: spec})
	if err != nil {
		t.Fatal(err)
	}
	return sign(t, string(payload))
}

func (e env) add(t *testing.T, id string, entry any) string {
	t.Helper()
	added, err := e.rdb.XAdd(context.Background(), &redis.XAddArgs{
		Stream: appresource.UpdatesStream, ID: id, Values: []any{appresource.UpdateField, entry},
	}).Result()
	if err != nil {
		t.Fatal(err)
	}
	return added
}

func (e env) pending() int {
	entries, _ := e.rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{
		Stream: appresource.UpdatesStream, Group: appresource.UpdatesGroup, Start: "-", End: "+", Count: page,
	}).Result()
	return len(entries)
}

func (e env) queued() int64 { return e.rdb.XLen(context.Background(), appresource.UpdatesStream).Val() }

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(waitFor); !ok(); time.Sleep(tick) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
	}
}

// Applied or refused for good, an entry leaves both the stream and the pending list.
func TestUpdateIsAppliedOnceAndRemoved(t *testing.T) {
	spec := map[string]any{revision: one}
	patched, upserted := call{name: shop, revision: float64(one)}, call{name: shop, created: true}
	signed := func(name string, spec map[string]any) func(*testing.T) any {
		return func(t *testing.T) any { return update(t, name, spec) }
	}
	cases := map[string]struct {
		entry  func(t *testing.T) any
		answer []int
		want   []call
		marked bool
	}{
		"patched":                 {signed(shop, spec), []int{http.StatusOK}, []call{patched}, true},
		"created on 404":          {signed(shop, spec), []int{http.StatusNotFound, http.StatusOK}, []call{patched, upserted}, true},
		"refused":                 {signed(shop, spec), []int{http.StatusBadRequest}, []call{patched}, false},
		"create with a bad field": {signed(shop, map[string]any{"name": one}), []int{http.StatusNotFound}, []call{{name: shop}}, false},
		"unsigned":                {func(*testing.T) any { return `{"name":"shop"}` }, nil, nil, false},
		"not JSON":                {func(t *testing.T) any { return sign(t, "{bad") }, nil, nil, false},
		"no name":                 {signed("", spec), nil, nil, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, statuses(c.answer...))
			id := e.add(t, "", c.entry(t)) // queued before any consumer group exists
			stop := e.start(t, waitFor, tick)
			waitUntil(t, "the entry to go", func() bool { return e.queued() == none })
			stop()
			testutil.Equal(t, pendingMsg, e.pending(), none)
			testutil.Equal(t, callsMsg, fmt.Sprint(e.client.seen()), fmt.Sprint(c.want))
			applied, _ := e.mr.Get(marker)
			testutil.Equal(t, "marker", applied == id, c.marked)
		})
	}
}

func TestTransientFailureIsRetried(t *testing.T) {
	cases := map[string]func(n int, c call) *response.GenericResponse{
		"by the worker":               statuses(http.StatusServiceUnavailable, http.StatusConflict, http.StatusOK),
		"after the worker gave it up": statuses(none, none, none, none, http.StatusOK),
		"without an answer": func(n int, _ call) *response.GenericResponse {
			if n == one {
				return nil
			}
			return status(http.StatusOK)
		},
		"after a panic": func(n int, _ call) *response.GenericResponse {
			if n == one {
				panic("poison")
			}
			return status(http.StatusOK)
		},
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, answer)
			e.start(t, idle, tick)
			e.add(t, "", update(t, shop, nil))
			waitUntil(t, applyMsg, func() bool { return len(e.client.seen()) > one && e.queued() == none })
			testutil.Equal(t, pendingMsg, e.pending(), none)
		})
	}
}

func TestUpdatesOfOneApplicationStayInOrder(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	for i := range perApp {
		for _, name := range []string{shop, cart} {
			e.add(t, "", update(t, name, map[string]any{revision: i}))
		}
	}
	e.start(t, waitFor, tick)
	waitUntil(t, "every update to apply", func() bool { return e.queued() == none })
	next := map[string]int{}
	for _, c := range e.client.seen() {
		testutil.Equal(t, c.name, c.revision, any(float64(next[c.name])))
		next[c.name]++
	}
	testutil.Equal(t, "applied", next[shop]+next[cart], perApp+perApp)
}

// The newer update may have gone through another replica, so the marker in Valkey decides, not this process.
func TestAnOlderUpdateNeverFollowsANewerOne(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	if err := e.mr.Set(marker, farID); err != nil {
		t.Fatal(err)
	}
	e.add(t, "", update(t, shop, nil))
	e.start(t, waitFor, tick)
	waitUntil(t, "the old update to go", func() bool { return e.queued() == none })
	testutil.Equal(t, callsMsg, len(e.client.seen()), none)
	applied, _ := e.mr.Get(marker)
	testutil.Equal(t, "marker", applied, farID)
}

func TestAMalformedMarkerBlocksNothing(t *testing.T) {
	for _, planted := range []string{"junk", "12-junk"} {
		e := newEnv(t, statuses(http.StatusOK))
		if err := e.mr.Set(marker, planted); err != nil {
			t.Fatal(err)
		}
		e.add(t, "", update(t, shop, nil))
		e.start(t, waitFor, tick)
		waitUntil(t, applyMsg, func() bool { return len(e.client.seen()) == one && e.queued() == none })
	}
}

func TestADeadReplicasEntryIsTakenOver(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	e.add(t, "", update(t, shop, nil))
	ctx := context.Background()
	if err := e.rdb.XGroupCreate(ctx, appresource.UpdatesStream, appresource.UpdatesGroup, "0").Err(); err != nil {
		t.Fatal(err)
	}
	read := &redis.XReadGroupArgs{Group: appresource.UpdatesGroup, Consumer: deadOne, Streams: []string{appresource.UpdatesStream, ">"}}
	if err := e.rdb.XReadGroup(ctx, read).Err(); err != nil {
		t.Fatal(err)
	}
	e.start(t, idle, tick)
	waitUntil(t, "the entry to be taken over", func() bool { return len(e.client.seen()) == one && e.queued() == none })
	testutil.Equal(t, pendingMsg, e.pending(), none)
}

// Valkey back on an empty volume has neither stream nor group.
func TestAGroupLostWithValkeysDataIsMadeAgain(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	e.start(t, waitFor, tick)
	waitUntil(t, "the consumer group", func() bool {
		groups, err := e.rdb.XInfoGroups(context.Background(), appresource.UpdatesStream).Result()
		return err == nil && len(groups) == one
	})
	e.mr.FlushAll()
	e.add(t, "", update(t, shop, nil))
	waitUntil(t, applyMsg, func() bool { return len(e.client.seen()) == one && e.queued() == none })
}

func TestAnExpiredUpdateIsTrimmed(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	e.add(t, expiredID, update(t, shop, nil))
	e.add(t, "", update(t, cart, nil))
	e.start(t, waitFor, tick)
	waitUntil(t, "the stream to empty", func() bool { return e.queued() == none })
	testutil.Equal(t, callsMsg, fmt.Sprint(e.client.seen()), fmt.Sprint([]call{{name: cart}}))
}

func TestAnOutageKeepsTheUpdate(t *testing.T) {
	e := newEnv(t, nil)
	e.client.answer = func(n int, _ call) *response.GenericResponse {
		if n == one {
			e.mr.Close() // the apply succeeds, its ack doesn't
		}
		return status(http.StatusOK)
	}
	stop := e.start(t, idle, tick)
	e.add(t, "", update(t, shop, nil))
	waitUntil(t, "the first apply", func() bool { return len(e.client.seen()) == one })
	stop() // returns once the worker's ack has failed
	if err := e.mr.Restart(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the entry to still be pending", func() bool { return e.pending() == one })
	e.start(t, idle, tick)
	waitUntil(t, "the update to apply again", func() bool { return len(e.client.seen()) == twice && e.queued() == none })
}

func TestAStartDuringAnOutageRecovers(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	e.mr.SetError("LOADING")
	e.start(t, idle, tick)
	time.Sleep(idle)
	e.mr.SetError("")
	e.add(t, "", update(t, shop, nil))
	waitUntil(t, applyMsg, func() bool { return len(e.client.seen()) == one && e.queued() == none })
}

func TestAnUnreadableMarkerLeavesTheUpdatePending(t *testing.T) {
	e := newEnv(t, statuses(http.StatusOK))
	if _, err := e.mr.Lpush(marker, "x"); err != nil {
		t.Fatal(err)
	}
	e.add(t, "", update(t, shop, nil))
	e.start(t, idle, tick)
	waitUntil(t, "the entry to be read", func() bool { return e.pending() == one })
	time.Sleep(idle)
	testutil.Equal(t, callsMsg, len(e.client.seen()), none)
	e.mr.Del(marker)
	waitUntil(t, applyMsg, func() bool { return len(e.client.seen()) == one && e.queued() == none })
}

// A stop neither waits out a retry nor drops what still fails, full queues included.
func TestStopLeavesAFailingUpdatePending(t *testing.T) {
	e := newEnv(t, statuses(http.StatusServiceUnavailable))
	for range perApp {
		e.add(t, "", update(t, shop, nil))
	}
	stop := e.start(t, waitFor, time.Hour)
	waitUntil(t, "the first attempt", func() bool { return len(e.client.seen()) == one && e.pending() > none })
	stop()
	testutil.Equal(t, "kept", e.queued(), int64(perApp))
}

func TestDefaultSettingsReadTheWorkerCount(t *testing.T) {
	const standard = constants.ApplyWorkerCount
	for value, want := range map[string]int{"": standard, "x": standard, "-1": standard, "2": twice} {
		t.Setenv(constants.EnvApplyWorkers, value)
		testutil.Equal(t, "workers for "+value, applyupdates.DefaultSettings().Workers, want)
	}
}
