package authzcache

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	roledata "github.com/telark/telark/internal/data/resources/role"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	rediscache "github.com/telark/telark/internal/x-ware/redis/cache"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	exprdb "github.com/telark/telark/services/exporter/internal/redis"
)

const (
	grantsUserID  = "u-victim"
	plantedGrants = `{"scopes":{"settings":"owner"},"rules":{}}`
	// A key a Secret holds, which the cache's own never is.
	secretHeldKey = "test-events-signing-key"

	generationKey = "authz:generation"
	// Below any generation a bump leaves behind.
	rolledBackGen = "0"

	signWithTokenFailed = "SignGrantsEntry failed"
)

// Redis is untrusted, so a cached grant is attacker-controllable. An
// entry without a valid signature must be ignored, not obeyed — otherwise
// anyone able to write one key grants themselves any permission. The cache's key is this
// process's own, so an entry signed with a key read from a Secret is as planted as a bare one.
func TestPlantedGrantsAreNotTrusted(t *testing.T) {
	plant := map[string]func(gen string) string{
		"unsigned": func(string) string { return plantedGrants },
		"signed with a key a Secret holds": func(gen string) string {
			binding := rediscache.BuildKey(constants.AuthzKeyGrants, gen, grantsUserID)
			signed, _ := xauthz.SignRedisEntry(secretHeldKey, binding, `{"issuedAt":`+strconv.FormatInt(time.Now().Unix(), 10)+`,"grants":{}}`)
			return signed
		},
	}
	for name, entry := range plant {
		t.Run(name, func(t *testing.T) {
			mr := miniredis.RunT(t)
			client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = client.Close() })
			exprdb.Set(client)

			gen := currentGeneration(t, mr)
			if err := mr.Set(cacheKey(gen), entry(gen)); err != nil {
				t.Fatalf("planting the cache entry: %v", err)
			}

			if _, err := authz.NewResolver().GrantsForUser(grantsUserID); err == nil {
				t.Fatal("planted grants were accepted as this user's permissions")
			}
		})
	}
}

// Rejecting a planted entry only proves something if the key it was planted at
// is the key the cache actually reads, so the same key must work when signed.
func TestSignedGrantsAtTheCacheKeyAreUsed(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	exprdb.Set(client)

	plantSigned(t, mr, currentGeneration(t, mr), time.Now())

	grants, err := authz.NewResolver().GrantsForUser(grantsUserID)
	if err != nil {
		t.Fatalf("a correctly signed cache entry was not used: %v", err)
	}
	if grants.Levels[roledata.ScopeSettings] != roledata.PermissionLevelReadOnly {
		t.Errorf("grants = %+v, want the signed entry's levels", grants)
	}
}

func readOnlySettings() xauthz.Grants {
	return xauthz.Grants{Levels: map[string]roledata.PermissionLevel{roledata.ScopeSettings: roledata.PermissionLevelReadOnly}}
}

func cacheKey(gen string) string {
	return "authz:grants:" + gen + ":" + grantsUserID
}

// The rollback floor lives as long as the process, across fresh Redis instances, so a test
// moves the generation past it the way a role edit does and plants at that generation.
func currentGeneration(t *testing.T, mr *miniredis.Miniredis) string {
	t.Helper()
	authz.BumpGeneration(context.Background())
	gen, err := mr.Get(generationKey)
	if err != nil {
		t.Fatalf("reading the generation: %v", err)
	}
	return gen
}

func plantSigned(t *testing.T, mr *miniredis.Miniredis, gen string, issuedAt time.Time) {
	t.Helper()
	signed, ok := authz.SignGrantsEntry(gen, grantsUserID, readOnlySettings(), issuedAt)
	if !ok {
		t.Fatal(signWithTokenFailed)
	}
	if err := mr.Set(cacheKey(gen), signed); err != nil {
		t.Fatalf("planting %s: %v", cacheKey(gen), err)
	}
}

// Signed entries are copyable out of an untrusted Redis; pinning the
// generation back to theirs, or keeping them past the TTL, must not replay them.
func TestReplayedGrantsAreNotTrusted(t *testing.T) {
	tests := []struct {
		name       string
		rolledBack bool
		issuedAt   time.Time
		wantUsed   bool
	}{
		{"current generation, fresh", false, time.Now(), true},
		{"generation rolled back", true, time.Now(), false},
		{"entry older than the TTL", false, time.Now().Add(-2 * constants.AuthzGrantsTTL), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mr := miniredis.RunT(t)
			client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = client.Close() })
			exprdb.Set(client)

			seen := currentGeneration(t, mr)
			plantSigned(t, mr, seen, time.Now())
			if _, err := authz.NewResolver().GrantsForUser(grantsUserID); err != nil {
				t.Fatalf("priming at generation %s: %v", seen, err)
			}

			replayed := seen
			if tt.rolledBack {
				replayed = rolledBackGen
			}
			plantSigned(t, mr, replayed, tt.issuedAt)
			if err := mr.Set(generationKey, replayed); err != nil {
				t.Fatal(err)
			}
			_, err := authz.NewResolver().GrantsForUser(grantsUserID)
			if used := err == nil; used != tt.wantUsed {
				t.Fatalf("replayed entry used = %v, want %v (err %v)", used, tt.wantUsed, err)
			}
		})
	}
}
