package reshandlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gorilla/mux"
	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	insightsdata "github.com/telark/telark/internal/data/insights"
	applicationmodel "github.com/telark/telark/internal/data/resources/application"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/coordination"
	"github.com/telark/telark/services/discovery/internal/handlers/resources/applications"
	redishelper "github.com/telark/telark/services/discovery/internal/helpers/redis"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	siblingApp        = shopApp + "-2"
	analyzerNamespace = "lab"
	indexScore        = 1.0
	refSeparator      = ","
)

// The Redis client is cached for the process, so the server it binds to outlives every run (-count).
var redisServer *miniredis.Miniredis

func TestMain(m *testing.M) {
	mr, err := miniredis.Run()
	if err != nil {
		panic(err)
	}
	redisServer = mr
	if err := os.Setenv("REDIS_HOST", mr.Host()); err != nil {
		panic(err)
	}
	if err := os.Setenv("REDIS_PORT", mr.Port()); err != nil {
		panic(err)
	}
	m.Run()
	mr.Close()
}

func resetApplication(name string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", http.NoBody)
	applications.ResetApplication(rec, mux.SetURLVars(req, map[string]string{constants.NameParam: name}))
	return rec
}

func jsonResponse(t *testing.T, status int, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}
}

// The exporter host is a fixed cluster DNS name, so its answers are served by
// swapping the default transport the rest client dials through.
func stubExporter(t *testing.T, answer func(*http.Request) *http.Response) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) { return answer(r), nil })
	t.Cleanup(func() { http.DefaultTransport = prev })
}

func storedAnswer(t *testing.T, app applicationmodel.Application) map[string]any {
	t.Helper()
	return map[string]any{"status": http.StatusOK, "data": app}
}

// The exporter serves the stored app but refuses the CRD delete, so the reset
// fails with 502 after purging Redis. The cooldown armed before the attempt must
// be gone afterwards, or the operator's retry would come back 200 without
// deleting anything. Keys of an app whose name merely starts with the reset
// app's name stay: the old `<app>*` patterns wiped them too.
func TestResetApplicationFailureClearsCooldown(t *testing.T) {
	mr := redisServer
	t.Cleanup(mr.FlushAll)
	ctx, cancel := context.WithTimeout(context.Background(), constants.AppResetHandlerTimeout)
	defer cancel()
	if redishelper.NewRedisClientWithRetry(ctx) == nil {
		t.Fatal("redis client not installed")
	}
	stubExporter(t, func(r *http.Request) *http.Response {
		if r.Method == http.MethodDelete {
			return jsonResponse(t, http.StatusBadGateway, map[string]any{"status": http.StatusBadGateway, "message": "exporter down"})
		}
		return jsonResponse(t, http.StatusOK, storedAnswer(t, applicationmodel.Application{Name: shopApp}))
	})
	// Left behind, the floor defers the reset app's first flushes as stale for
	// up to 10 min and the pending set is reused for a generation it no longer has.
	stale := []string{
		constants.KeyPrefixHistoryFloor + shopApp,
		constants.KeyPrefixSnapshotPending + shopApp,
		constants.KeyPrefixHistoryPost + shopApp,
		constants.KeyPrefixHistoryRecorded + shopApp,
		constants.KeyPrefixCoalesceBuffer + shopApp,
		// A dropped delete's pre-images would otherwise hand the pre-reset state to the app's next CR.
		constants.KeyPrefixCoalesceHeld + shopApp,
		constants.KeyPrefixIncidentState + shopApp,
		constants.KeyPrefixGraceScale + shopApp,
		constants.KeyPrefixLockApp + shopApp,
		// A recreated app would inherit the analyzer's cards and drop its first incident job as cooling down.
		insightsdata.DocumentKey(analyzerNamespace, shopApp),
		insightsdata.CooldownAutoKeyPrefix + analyzerNamespace + constants.ColonSeparator + shopApp,
		insightsdata.CooldownManualKeyPrefix + analyzerNamespace + constants.ColonSeparator + shopApp,
	}
	sibling := []string{
		constants.KeyPrefixIncidentState + siblingApp,
		constants.KeyPrefixGraceScale + siblingApp,
		constants.KeyPrefixLockApp + siblingApp,
		constants.ForceSyncStateKeyPrefix + siblingApp,
		insightsdata.DocumentKey(analyzerNamespace, siblingApp),
		insightsdata.DocumentKey(shopApp, siblingApp),
	}
	for _, key := range append(stale, sibling...) {
		if err := mr.Set(key, "1"); err != nil {
			t.Fatal(err)
		}
	}
	// Left behind, the Insights page lists the gone app until the analyzer's sweep misses it twice.
	keptRefs := []string{analyzerNamespace + constants.PathSeparator + siblingApp, shopApp + "/web"}
	seedAnalyzerRefs(t, mr, keptRefs)
	seedAnalyzerRefs(t, mr, []string{analyzerNamespace + constants.PathSeparator + shopApp, "other/" + shopApp})

	testutil.Equal(t, "first reset", resetApplication(shopApp).Code, http.StatusBadGateway)
	testutil.Equal(t, "cooldown cleared", mr.Exists(constants.KeyPrefixResetCooldown+shopApp), false)
	for _, key := range stale {
		testutil.Equal(t, key+" purged", mr.Exists(key), false)
	}
	for _, key := range sibling {
		testutil.Equal(t, key+" kept", mr.Exists(key), true)
	}
	expectAnalyzerRefs(t, mr, keptRefs)
	testutil.Equal(t, "retry after failure", resetApplication(shopApp).Code, http.StatusBadGateway)
}

// The analyzer's index member and usage and review fields of each app ref.
func seedAnalyzerRefs(t *testing.T, mr *miniredis.Miniredis, refs []string) {
	t.Helper()
	for _, ref := range refs {
		if _, err := mr.ZAdd(insightsdata.IndexKey, indexScore, ref); err != nil {
			t.Fatal(err)
		}
		mr.HSet(constants.KeyAnalyzerUsage, ref, "{}")
		mr.HSet(constants.KeyAnalyzerReview, ref, "3:1")
	}
}

// Every ref sorts the same way (one score), so the index and both hashes list exactly `want`.
func expectAnalyzerRefs(t *testing.T, mr *miniredis.Miniredis, want []string) {
	t.Helper()
	members, err := mr.ZMembers(insightsdata.IndexKey)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "index members", strings.Join(members, refSeparator), strings.Join(want, refSeparator))
	for _, key := range []string{constants.KeyAnalyzerUsage, constants.KeyAnalyzerReview} {
		fields, err := mr.HKeys(key)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Equal(t, key+" fields", strings.Join(fields, refSeparator), strings.Join(want, refSeparator))
	}
}

// Resetting or syncing an application the store does not know answered 200 and 500.
func TestResetAndSyncOfUnknownApplicationAre404(t *testing.T) {
	stubExporter(t, func(*http.Request) *http.Response {
		return jsonResponse(t, http.StatusNotFound, map[string]any{"status": http.StatusNotFound, "message": "not found"})
	})
	testutil.Equal(t, "reset", resetApplication("nope").Code, http.StatusNotFound)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
	applications.SyncApplication(rec, mux.SetURLVars(req, map[string]string{constants.NameParam: "nope"}))
	testutil.Equal(t, "sync", rec.Code, http.StatusNotFound)
}

// A leader ID is a pod name, which no DNS resolves behind a ClusterIP Service;
// the forward must dial the address the leader advertised with its heartbeat.
func TestLeaderResetURLUsesAdvertisedAddress(t *testing.T) {
	got := applications.LeaderResetURL("10.0.1.7", shopApp)
	testutil.Equal(t, "forward url", got, "http://10.0.1.7:8080/api/v1/applications/shop/reset")
}

const (
	selfPodID       = "telark-discovery-service-5d6c4d9d58-aaaaa"
	leaderPodID     = "telark-discovery-service-5d6c4d9d58-b27wn"
	leaderIP        = "10.0.1.7"
	podNamespace    = "telark"
	discoveryLabel  = "discovery-service"
	otherComponent  = "redis"
	attackerAddress = "10.9.9.9"
	forwardPath     = "/"
)

func pod(name, component, ip string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: podNamespace, Labels: map[string]string{constants.LabelComponent: component}},
		Status:     corev1.PodStatus{PodIP: ip},
	}
}

// Redis is untrusted: its leader address is used only when the API server confirms a discovery
// pod of that name holds it.
func TestVerifiedReplicaAddress(t *testing.T) {
	cases := []struct {
		name       string
		advertised string
		leader     *corev1.Pod
		wantErr    bool
	}{
		{"matching discovery pod", leaderIP, pod(leaderPodID, discoveryLabel, leaderIP), false},
		{"address not an ip", "evil.example.com", pod(leaderPodID, discoveryLabel, leaderIP), true},
		{"address of another pod", attackerAddress, pod(leaderPodID, discoveryLabel, leaderIP), true},
		{"leader not a discovery pod", leaderIP, pod(leaderPodID, otherComponent, leaderIP), true},
		{"leader pod missing", leaderIP, nil, true},
		{"nothing advertised", constants.EmptyString, pod(leaderPodID, discoveryLabel, leaderIP), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mr := testutil.RedisEnv(t)
			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			defer func() { _ = rdb.Close() }()
			ctx := context.Background()
			coordination.AdvertiseReplica(ctx, rdb, leaderPodID, c.advertised)
			objects := []runtime.Object{pod(selfPodID, discoveryLabel, "10.0.1.8")}
			if c.leader != nil {
				objects = append(objects, c.leader)
			}
			pods := fake.NewClientset(objects...).CoreV1().Pods(podNamespace)
			got, err := coordination.VerifiedReplicaAddress(ctx, rdb, pods, selfPodID, leaderPodID)
			testutil.Equal(t, "error", err != nil, c.wantErr)
			if !c.wantErr {
				testutil.Equal(t, "address", got, leaderIP)
			}
		})
	}
}

// The forward must not relay the caller's credentials: only this replica's service token and
// the verified caller id reach the leader.
func TestBuildLeaderResetRequestDropsInboundHeaders(t *testing.T) {
	const (
		serviceToken = "replica-service-token"
		tokenMode    = 0o600
		callerID     = "u-verified"
	)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(serviceToken), tokenMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv(dataconstants.EnvServiceTokenFile, tokenFile)
	inbound := httptest.NewRequestWithContext(t.Context(), http.MethodPost, forwardPath, http.NoBody)
	inbound.Header.Set(dataconstants.HeaderSessionToken, "user-session")
	inbound.Header.Set(dataconstants.HeaderServiceToken, "caller-service-token")
	inbound.Header.Set(constants.HeaderUserID, "spoofed")
	inbound.Header.Set("Authorization", "Bearer x")
	inbound.Header.Set("Cookie", "a=b")
	inbound = inbound.WithContext(xauthz.WithIdentity(inbound.Context(), xauthz.Identity{UserID: callerID}))

	req, err := applications.BuildLeaderResetRequest(context.Background(), inbound, applications.LeaderResetURL(leaderIP, shopApp))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "service token", req.Header.Get(dataconstants.HeaderServiceToken), serviceToken)
	testutil.Equal(t, "user id", req.Header.Get(constants.HeaderUserID), callerID)
	testutil.Equal(t, "header count", len(req.Header), constants.TwoValue)
}
