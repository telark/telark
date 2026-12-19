package writes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	authdata "github.com/telark/telark/internal/api/auth"
	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/routes"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	otherUserID    = "u-00002-0000-0002"
	ownerToken     = "owner-token"
	secondToken    = "second-token"
	otherToken     = "other-token"
	missingToken   = "missing-token"
	sessionsPrefix = "/api/v1/auth/sessions/"
)

func sessionSeed(token, owner string) seed {
	md := v1alpha1.SessionMetadata
	return crSeed(md, object(md, authdata.SessionName(token), map[string]any{"userId": owner}, nil))
}

func deleteRequest(name string, identity xauthz.Identity) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodDelete, sessionsPrefix+name, nil)
	return r.WithContext(xauthz.WithIdentity(r.Context(), identity))
}

// Revoking another device is limited to the caller's own sessions; someone
// else's reads as missing so the route cannot probe for names.
func TestGuardOwnSessionName(t *testing.T) {
	installFake(t, sessionSeed(ownerToken, userID), sessionSeed(otherToken, otherUserID))
	owner := xauthz.Identity{UserID: userID}

	cases := []struct {
		name     string
		session  string
		identity xauthz.Identity
		want     bool
		code     int
	}{
		{"own session", authdata.SessionName(ownerToken), owner, true, http.StatusOK},
		{"another account's session", authdata.SessionName(otherToken), owner, false, http.StatusNotFound},
		{"missing session", authdata.SessionName(missingToken), owner, false, http.StatusNotFound},
		{"internal caller", authdata.SessionName(otherToken), xauthz.Identity{Internal: true}, true, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if got := authz.GuardOwnSessionName(w, deleteRequest(tc.session, tc.identity), tc.session); got != tc.want || w.Code != tc.code {
				t.Fatalf("GuardOwnSessionName = %v (%d), want %v (%d)", got, w.Code, tc.want, tc.code)
			}
		})
	}
}

// GET self names the session: the browser holds it only in an HttpOnly cookie, and the name tells it which listed
// device it is.
func TestGetSelfNamesTheSession(t *testing.T) {
	rbacMode(t, true)
	w := getSelf(t, userID)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK {
		t.Fatalf("GET self = %d %s (%v)", w.Code, w.Body.String(), err)
	}
	name, _, _ := unstructured.NestedString(body, "data", "metadata", "name")
	if name != authdata.SessionName(ownerToken) {
		t.Fatalf("metadata.name = %q, want %q", name, authdata.SessionName(ownerToken))
	}
}

func getSelf(t *testing.T, owner string) *httptest.ResponseRecorder {
	t.Helper()
	md := v1alpha1.SessionMetadata
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	installFake(t, defaultConfig(), crSeed(md, object(md, authdata.SessionName(ownerToken),
		map[string]any{"userId": owner, "expiresTimestamp": future}, nil)))
	optimizer := performance.NewOptimizer(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}))
	t.Cleanup(optimizer.Close)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, sessionsPrefix+authdata.SessionRefSelf, nil)
	r.Header.Set(apiconstants.HeaderSessionToken, ownerToken)
	r = r.WithContext(xauthz.WithIdentity(r.Context(), xauthz.Identity{UserID: owner}))
	w := httptest.NewRecorder()
	router.NewRouter(routes.InitRoutes(optimizer, nil)).ServeHTTP(w, r)
	return w
}

// A replica still in RBAC mode during a switch can mint another account's session: single-admin mode answers it as
// unknown, both to services reading it and to the exporter's own resolver.
func TestSingleAdminResolvesOnlyAdminsSessions(t *testing.T) {
	cases := []struct {
		rbac   bool
		owner  string
		served bool
	}{
		{rbac: false, owner: constants.AdminUserName, served: true},
		{rbac: false, owner: userID, served: false},
		{rbac: true, owner: userID, served: true},
		{rbac: true, owner: constants.AdminUserName, served: true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("rbac=%t/%s", tc.rbac, tc.owner), func(t *testing.T) {
			rbacMode(t, tc.rbac)
			w := getSelf(t, tc.owner)
			resolved, err := authz.NewResolver().UserIDForToken(ownerToken)
			if tc.served {
				if w.Code != http.StatusOK || err != nil || resolved != tc.owner {
					t.Fatalf("GET self = %d, resolve = %q, %v; want 200 and %q", w.Code, resolved, err, tc.owner)
				}
				return
			}
			if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), string(constants.ErrSessionNotFound)) {
				t.Fatalf("GET self = %d %s, want 404 %q", w.Code, w.Body.String(), constants.ErrSessionNotFound)
			}
			if !errors.Is(err, xauthz.ErrNotFound) || resolved != constants.EmptyString {
				t.Fatalf("resolve = %q, %v, want %v", resolved, err, xauthz.ErrNotFound)
			}
		})
	}
}

// "self" also fits {name}; the self route is registered first so it keeps it,
// and anything that is not a session name is refused before any lookup.
func TestDeleteSessionByNameRouting(t *testing.T) {
	client := installFake(t, sessionSeed(ownerToken, userID), sessionSeed(secondToken, userID), sessionSeed(otherToken, otherUserID))
	optimizer := performance.NewOptimizer(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}))
	t.Cleanup(optimizer.Close)
	rt := router.NewRouter(routes.InitRoutes(optimizer, nil))
	owner := xauthz.Identity{UserID: userID}

	notAName := httptest.NewRecorder()
	rt.ServeHTTP(notAName, deleteRequest(otherToken, owner))
	if notAName.Code != http.StatusBadRequest {
		t.Errorf("raw token in the path = %d, want %d", notAName.Code, http.StatusBadRequest)
	}

	foreign := httptest.NewRecorder()
	rt.ServeHTTP(foreign, deleteRequest(authdata.SessionName(otherToken), owner))
	if foreign.Code != http.StatusNotFound {
		t.Errorf("another account's session = %d, want %d", foreign.Code, http.StatusNotFound)
	}

	own := httptest.NewRecorder()
	rt.ServeHTTP(own, deleteRequest(authdata.SessionName(ownerToken), owner))
	if own.Code != http.StatusOK {
		t.Fatalf("own session = %d, want %d: %s", own.Code, http.StatusOK, own.Body.String())
	}
	for _, w := range writes(t, client) {
		t.Errorf("revoke wrote instead of deleting: %v", w.body)
	}

	selfRequest := deleteRequest(authdata.SessionRefSelf, owner)
	selfRequest.Header.Set(apiconstants.HeaderSessionToken, secondToken)
	self := httptest.NewRecorder()
	rt.ServeHTTP(self, selfRequest)
	if self.Code != http.StatusOK {
		t.Errorf("self with X-Session-Token = %d, want the self route's %d (the {name} route refuses self)", self.Code, http.StatusOK)
	}
}

// A session auth creates is stored under the hash of its token, never the token itself.
func TestCreateSessionStoresTheHashedName(t *testing.T) {
	client := installFake(t, defaultConfig())
	path := "/api/v1/internal/auth/users/" + userID + "/sessions"
	if w := serviceCall(t, http.MethodPost, path, `{"sessionToken":"`+forgedID+`"}`); w.Code != http.StatusOK {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	md := v1alpha1.SessionMetadata
	list, err := client.Resource(gvrOf(md)).Namespace(md.Namespace).List(t.Context(), metav1.ListOptions{})
	if err != nil || len(list.Items) != constants.DefaultIncrementValue {
		t.Fatalf("stored sessions = %v (err %v), want one", list, err)
	}
	if name := list.Items[firstItem].GetName(); strings.Contains(name, forgedID) {
		t.Fatalf("session name %q carries the token", name)
	}
}
