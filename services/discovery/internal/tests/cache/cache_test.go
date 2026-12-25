package cache

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/discovery/cache"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const (
	docNamespace = "prod"
	docApp       = "api"

	docVersion  = 3
	docSteps    = 4
	docInsights = 1
	docRuns     = 2
)

// The cache key must stay lockstep with the analyzer's document writer.
func TestCacheKey(t *testing.T) {
	testutil.Equal(t, "key", cache.CacheKey(docNamespace, docApp), "analyzer:prod:api")
}

func newRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return mr, rdb
}

func absent(got []*application.AppInsights) bool {
	return len(got) == constants.DefaultAddValue && got[constants.DefaultInitValue] == nil
}

func TestGetInsightsNilClientMissAndDown(t *testing.T) {
	ctx := t.Context()
	key := cache.CacheKey(docNamespace, docApp)
	if got := cache.GetInsights(ctx, nil, []string{key}); !absent(got) {
		t.Fatalf("nil client = %v", got)
	}
	mr, rdb := newRedis(t)
	if got := cache.GetInsights(ctx, rdb, nil); len(got) != constants.DefaultInitValue {
		t.Fatalf("no keys = %v", got)
	}
	if got := cache.GetInsights(ctx, rdb, []string{cache.CacheKey(docNamespace, "missing")}); !absent(got) {
		t.Fatalf("missing = %v", got)
	}
	mr.Close()
	if got := cache.GetInsights(ctx, rdb, []string{key}); !absent(got) {
		t.Fatalf("valkey down = %v", got)
	}
}

// One read answers every key, each at its own index.
func TestGetInsightsParsesDocument(t *testing.T) {
	mr, rdb := newRedis(t)
	doc := `{"version":3,"lastRun":{"status":"succeeded","trigger":"manual","runId":"r1","model":"qwen3:4b","steps":4},` +
		`"insights":[{"id":"i1","kind":"incident","title":"crash loop","status":"open","runs":2,` +
		`"evidence":[{"type":"event","ref":"prod/api-1"}]}]}`
	if err := mr.Set(cache.CacheKey(docNamespace, docApp), doc); err != nil {
		t.Fatal(err)
	}
	found := cache.GetInsights(t.Context(), rdb, []string{cache.CacheKey(docNamespace, "missing"), cache.CacheKey(docNamespace, docApp)})
	got := found[constants.DefaultAddValue]
	if found[constants.DefaultInitValue] != nil || got == nil {
		t.Fatalf("miss, hit = %v", found)
	}
	testutil.Equal(t, "version", got.Version, docVersion)
	testutil.Equal(t, "status", got.LastRun.Status, "succeeded")
	testutil.Equal(t, "runId", got.LastRun.RunID, "r1")
	testutil.Equal(t, "steps", got.LastRun.Steps, docSteps)
	testutil.Equal(t, "insights", len(got.Insights), docInsights)
	testutil.Equal(t, "title", got.Insights[0].Title, "crash loop")
	testutil.Equal(t, "runs", got.Insights[0].Runs, docRuns)
	testutil.Equal(t, "evidence", got.Insights[0].Evidence[0].Ref, "prod/api-1")
}

func TestGetInsightsLegacyDocumentIsNil(t *testing.T) {
	mr, rdb := newRedis(t)
	legacy := `{"summary":"web app","enrichedAt":"2026-01-01T00:00:00","tech_stack":["go"]}`
	if err := mr.Set(cache.CacheKey(docNamespace, docApp), legacy); err != nil {
		t.Fatal(err)
	}
	if got := cache.GetInsights(t.Context(), rdb, []string{cache.CacheKey(docNamespace, docApp)}); !absent(got) {
		t.Fatalf("legacy = %v", got)
	}
}
