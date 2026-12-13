package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	roledata "github.com/telark/telark/internal/data/resources/role"
	"github.com/telark/telark/internal/x-ware/authz"
)

const (
	testGeneration = "7"
	testLinkDigest = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

// The stamp fences writes on the bootstrap account, so the handler reads one only from a peer service: a session, the
// bootstrap account's own included, can't stamp its request, and a public route forwards none.
func TestCeremonyStampReachesTheHandlerOnlyFromAService(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)},
	}
	cases := []struct {
		name, route, credential, token string
		kept                           bool
	}{
		{"a service", testInternalKey, dataconstants.HeaderServiceToken, testServiceToken, true},
		{"a session", testRouteKey, dataconstants.HeaderSessionToken, testSessionToken, false},
		{"a public route", testPublicKey, dataconstants.EmptyString, dataconstants.EmptyString, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mw, err := authz.New(newTestConfig(resolver))
			if err != nil {
				t.Fatal(err)
			}
			r := request(c.route)
			if c.credential != dataconstants.EmptyString {
				r.Header.Set(c.credential, c.token)
			}
			r.Header.Set(dataconstants.HeaderAuthGeneration, testGeneration)
			r.Header.Set(dataconstants.HeaderAuthLink, testLinkDigest)
			called := false
			var generation, link string
			rec := httptest.NewRecorder()
			mw(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
				called = true
				generation = req.Header.Get(dataconstants.HeaderAuthGeneration)
				link = req.Header.Get(dataconstants.HeaderAuthLink)
			})).ServeHTTP(rec, r)
			if !called {
				t.Fatalf("status = %d, want the handler called", rec.Code)
			}
			want := map[bool][]string{true: {testGeneration, testLinkDigest}, false: {dataconstants.EmptyString, dataconstants.EmptyString}}[c.kept]
			if generation != want[0] || link != want[1] {
				t.Errorf("stamp = %q, %q, want %q, %q", generation, link, want[0], want[1])
			}
		})
	}
}
