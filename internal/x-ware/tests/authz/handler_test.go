package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	restbase "github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	roledata "github.com/telark/telark/internal/api/resources/role"
	"github.com/telark/telark/internal/api/router"
	"github.com/telark/telark/internal/x-ware/authz"
)

const (
	testServiceToken = "svc-secret"
	testService      = "auth"
	testPeerToken    = "svc-peer"
	testPeer         = "discovery"
	testSessionToken = "st-valid"
	testUserID       = "u-00001-0000-0001"
	testRouteKey     = "user:patch"
	testPublicKey    = "status:liveness"
	testInternalKey  = "session:create"
	testAuthedKey    = "permissions:get"
	spoofedUserID    = "u-99999-9999-9999"
	msgStatusWant    = "status = %d, want %d"
	testRouteHeader  = "X-Test-Route"
)

var testRule = authz.RuleKey(roledata.ScopeUsers, "edituser")

type stubResolver struct {
	userID    string
	userErr   error
	grants    authz.Grants
	grantsErr error
}

func (s stubResolver) UserIDForToken(token string) (string, error) {
	if s.userErr != nil {
		return constants.EmptyString, s.userErr
	}
	if token != testSessionToken {
		return constants.EmptyString, authz.ErrNotFound
	}
	return s.userID, nil
}

func (s stubResolver) GrantsForUser(string) (authz.Grants, error) {
	if s.grantsErr != nil {
		return authz.Grants{}, s.grantsErr
	}
	return s.grants, nil
}

type stubServices map[string]string

func (s stubServices) ServiceForToken(_ context.Context, token string) (string, error) {
	if service, found := s[token]; found {
		return service, nil
	}
	return constants.EmptyString, authz.ErrServiceTokenInvalid
}

var errStub = &stubError{}

type stubError struct{}

func (*stubError) Error() string { return "stub" }

func levels(scope string, level roledata.PermissionLevel) map[string]roledata.PermissionLevel {
	return map[string]roledata.PermissionLevel{scope: level}
}

func newTestConfig(resolver authz.Resolver) authz.Config {
	return authz.Config{
		Resolver: resolver,
		Requirements: map[string]authz.Requirement{
			testRouteKey: {
				Scope:    roledata.ScopeUsers,
				MinLevel: roledata.PermissionLevelContributor,
				Rule:     testRule,
			},
			testPublicKey:   {Access: authz.AccessPublic},
			testInternalKey: {Access: authz.AccessInternal},
			testAuthedKey:   {Access: authz.AccessAuthenticated},
		},
		RouteKey: func(r *http.Request) string { return r.Header.Get(testRouteHeader) },
		Services: stubServices{testServiceToken: testService, testPeerToken: testPeer},
		Callers:  map[string][]string{testInternalKey: {testService}, testRouteKey: {testService, testPeer}},
	}
}

// captured records what the wrapped handler actually saw, so tests can assert
// on the identity the middleware forwarded rather than only on status codes.
type captured struct {
	called   bool
	userID   string
	identity authz.Identity
}

func serve(t *testing.T, config authz.Config, r *http.Request) (*httptest.ResponseRecorder, *captured) {
	t.Helper()

	got := &captured{}
	mw, err := authz.New(config)
	if err != nil {
		t.Fatalf("authz.New() error = %v", err)
	}

	next := http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		got.called = true
		got.userID = req.Header.Get(constants.HeaderUserID)
		got.identity, _ = authz.FromContext(req.Context())
	})

	rec := httptest.NewRecorder()
	mw(next).ServeHTTP(rec, r)
	return rec, got
}

// A change, as the dashboard sends it: X-Requested-With lets a cookie session through the CSRF rule.
func request(routeKey string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, "/v1/users/u-1", nil)
	r.Header.Set(testRouteHeader, routeKey)
	r.Header.Set(constants.HeaderRequestedWith, "XMLHttpRequest")
	return r
}

// The browser's session rides in the cookie, which x-ware copies into the header the rest reads; a header wins. A
// change that carries no header credential needs X-Requested-With, public routes included (sign-in CSRF), while a
// read, a header token or the service token needs none.
func TestSessionCookieAndCSRF(t *testing.T) {
	resolver := stubResolver{userID: testUserID, grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)}}
	cookie := &http.Cookie{Name: constants.CookieSession, Value: testSessionToken, Secure: true, HttpOnly: true,
		SameSite: http.SameSiteStrictMode}
	cases := []struct {
		name   string
		method string
		route  string
		setup  func(r *http.Request)
		want   int
		user   string
	}{
		{"cookie change with the header", http.MethodPatch, testRouteKey, func(r *http.Request) {
			r.AddCookie(cookie)
			r.Header.Set(constants.HeaderRequestedWith, "XMLHttpRequest")
		}, http.StatusOK, testUserID},
		{"cookie change without it", http.MethodPatch, testRouteKey, func(r *http.Request) { r.AddCookie(cookie) },
			http.StatusForbidden, constants.EmptyString},
		{"cookie read", http.MethodGet, testAuthedKey, func(r *http.Request) { r.AddCookie(cookie) }, http.StatusOK, testUserID},
		{"header token change", http.MethodPatch, testRouteKey, func(r *http.Request) {
			r.Header.Set(constants.HeaderSessionToken, testSessionToken)
		}, http.StatusOK, testUserID},
		{"header beats cookie", http.MethodGet, testAuthedKey, func(r *http.Request) {
			r.AddCookie(cookie)
			r.Header.Set(constants.HeaderSessionToken, "st-other")
		}, http.StatusUnauthorized, constants.EmptyString},
		{"service token change", http.MethodPost, testInternalKey, func(r *http.Request) {
			r.Header.Set(constants.HeaderServiceToken, testServiceToken)
		}, http.StatusOK, constants.EmptyString},
		{"public change without the header", http.MethodPost, testPublicKey, func(*http.Request) {}, http.StatusForbidden,
			constants.EmptyString},
		{"public read", http.MethodGet, testPublicKey, func(*http.Request) {}, http.StatusOK, constants.EmptyString},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), c.method, "/v1/users/u-1", nil)
			r.Header.Set(testRouteHeader, c.route)
			c.setup(r)
			rec, got := serve(t, newTestConfig(resolver), r)
			if rec.Code != c.want {
				t.Fatalf(msgStatusWant, rec.Code, c.want)
			}
			if got.userID != c.user {
				t.Errorf("forwarded user = %q, want %q", got.userID, c.user)
			}
			if c.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), "csrf_header_missing") {
				t.Errorf("refusal %s lacks the csrf_header_missing code", rec.Body.String())
			}
		})
	}
}

// Two session cookies count as none (a sibling subdomain can plant one): a route that needs a session answers 401
// with session_cookie_duplicate, a public one still serves, and a sent session header still wins.
func TestDuplicateSessionCookies(t *testing.T) {
	resolver := stubResolver{userID: testUserID, grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)}}
	cases := []struct {
		route  string
		header string
		want   int
	}{
		{testAuthedKey, constants.EmptyString, http.StatusUnauthorized},
		{testPublicKey, constants.EmptyString, http.StatusOK},
		{testAuthedKey, testSessionToken, http.StatusOK},
	}
	for _, c := range cases {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/users/u-1", nil)
		r.Header.Set(testRouteHeader, c.route)
		if c.header != constants.EmptyString {
			r.Header.Set(constants.HeaderSessionToken, c.header)
		}
		for _, value := range []string{testSessionToken, "planted"} {
			r.AddCookie(&http.Cookie{Name: constants.CookieSession, Value: value, Secure: true, HttpOnly: true,
				SameSite: http.SameSiteStrictMode})
		}
		rec, got := serve(t, newTestConfig(resolver), r)
		if rec.Code != c.want {
			t.Fatalf("%s, header %q: "+msgStatusWant, c.route, c.header, rec.Code, c.want)
		}
		if c.want == http.StatusUnauthorized && (got.called || !strings.Contains(rec.Body.String(), "session_cookie_duplicate")) {
			t.Fatalf("%s: refusal %s, handler ran %v", c.route, rec.Body.String(), got.called)
		}
	}
}

// An https install reads only __Host-telark_session: it signs in, a plain cookie alone is no session, and a plain one
// beside it (planted by a sibling host) is no duplicate.
func TestHostPrefixedSessionCookie(t *testing.T) {
	t.Setenv(constants.EnvSessionCookieHostPrefix, "true")
	resolver := stubResolver{userID: testUserID, grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)}}
	hostCookie := constants.CookieSessionHostPrefix + constants.CookieSession
	if name := authz.SessionCookieName(); name != hostCookie {
		t.Fatalf("SessionCookieName() = %q, want %q", name, hostCookie)
	}
	cases := []struct {
		name    string
		cookies map[string]string
		want    int
	}{
		{"host-prefixed", map[string]string{hostCookie: testSessionToken}, http.StatusOK},
		{"plain alone", map[string]string{constants.CookieSession: testSessionToken}, http.StatusUnauthorized},
		{"plain beside it", map[string]string{hostCookie: testSessionToken, constants.CookieSession: "planted"}, http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/users/u-1", nil)
			r.Header.Set(testRouteHeader, testAuthedKey)
			for name, value := range c.cookies {
				r.AddCookie(&http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			rec, got := serve(t, newTestConfig(resolver), r)
			if rec.Code != c.want {
				t.Fatalf(msgStatusWant, rec.Code, c.want)
			}
			if c.want == http.StatusOK && got.userID != testUserID {
				t.Errorf("forwarded user = %q, want %q", got.userID, testUserID)
			}
		})
	}
}

func TestNewRejectsIncompleteConfig(t *testing.T) {
	base := newTestConfig(stubResolver{})

	tests := map[string]func(*authz.Config){
		"nil resolver":     func(c *authz.Config) { c.Resolver = nil },
		"nil requirements": func(c *authz.Config) { c.Requirements = nil },
		"nil route key":    func(c *authz.Config) { c.RouteKey = nil },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			config := base
			mutate(&config)
			if _, err := authz.New(config); err == nil {
				t.Fatal("expected error for incomplete config, got nil")
			}
		})
	}
}

func TestUnmappedRouteIsDenied(t *testing.T) {
	config := newTestConfig(stubResolver{})
	r := request("route:never-registered")
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, config, r)

	if rec.Code != http.StatusForbidden {
		t.Errorf(msgStatusWant, rec.Code, http.StatusForbidden)
	}
	if got.called {
		t.Error("handler ran for an unmapped route; default-deny is broken")
	}
}

func TestMissingSessionTokenIsUnauthorized(t *testing.T) {
	rec, got := serve(t, newTestConfig(stubResolver{}), request(testRouteKey))

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("handler ran without a session token")
	}
}

func TestInvalidSessionTokenIsUnauthorized(t *testing.T) {
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, "st-bogus")

	rec, got := serve(t, newTestConfig(stubResolver{userID: testUserID}), r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("handler ran with an invalid session token")
	}
}

// Only a backend that answered may deny; one that could not answer is reported
// as unavailable so the client retries instead of logging the user out.
func TestResolverErrorsAreVerdictsOrOutages(t *testing.T) {
	tests := map[string]struct {
		resolver stubResolver
		want     int
	}{
		"session not found":       {stubResolver{userErr: authz.ErrNotFound}, http.StatusUnauthorized},
		"session expired":         {stubResolver{userErr: authz.ErrSessionExpired}, http.StatusUnauthorized},
		"session gone upstream":   {stubResolver{userErr: fmt.Errorf("%w: 410", authz.ErrGone)}, http.StatusUnauthorized},
		"session backend down":    {stubResolver{userErr: errStub}, http.StatusServiceUnavailable},
		"user not found":          {stubResolver{userID: testUserID, grantsErr: authz.ErrNotFound}, http.StatusForbidden},
		"user not active":         {stubResolver{userID: testUserID, grantsErr: authz.ErrUserNotActive}, http.StatusForbidden},
		"user not found, wrapped": {stubResolver{userID: testUserID, grantsErr: fmt.Errorf("%w: u-1", authz.ErrNotFound)}, http.StatusForbidden},
		"grants backend down":     {stubResolver{userID: testUserID, grantsErr: errStub}, http.StatusServiceUnavailable},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			r := request(testRouteKey)
			r.Header.Set(constants.HeaderSessionToken, testSessionToken)

			rec, got := serve(t, newTestConfig(tc.resolver), r)

			if rec.Code != tc.want {
				t.Errorf(msgStatusWant, rec.Code, tc.want)
			}
			if got.called {
				t.Error("handler ran despite a resolver failure")
			}
		})
	}
}

// Only a suspended account's 403 carries a refusal code, so a client can end that
// session at once; a missing permission stays a plain 403.
func TestOnlySuspensionCarriesRefusalCode(t *testing.T) {
	readOnly := authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelReadOnly)}
	tests := map[string]struct {
		resolver stubResolver
		wantCode string
	}{
		"user suspended":     {stubResolver{userID: testUserID, grantsErr: authz.ErrUserSuspended}, "account_suspended"},
		"user not active":    {stubResolver{userID: testUserID, grantsErr: authz.ErrUserNotActive}, constants.EmptyString},
		"missing permission": {stubResolver{userID: testUserID, grants: readOnly}, constants.EmptyString},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			r := request(testRouteKey)
			r.Header.Set(constants.HeaderSessionToken, testSessionToken)

			rec, _ := serve(t, newTestConfig(tc.resolver), r)

			var body struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if rec.Code != http.StatusForbidden || body.Code != tc.wantCode {
				t.Errorf("status = %d, code = %q, want %d and %q", rec.Code, body.Code, http.StatusForbidden, tc.wantCode)
			}
		})
	}
}

func TestInsufficientLevelIsForbidden(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelReadOnly)},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusForbidden {
		t.Errorf(msgStatusWant, rec.Code, http.StatusForbidden)
	}
	if got.called {
		t.Error("ReadOnly identity reached a Contributor route")
	}
}

func TestSufficientLevelIsAllowed(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if !got.called {
		t.Fatal("handler did not run for an authorized request")
	}
	if got.identity.UserID != testUserID {
		t.Errorf("identity user = %q, want %q", got.identity.UserID, testUserID)
	}
}

func TestWildcardScopeGrantsAccess(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{Levels: levels(roledata.ScopeAll, roledata.PermissionLevelAdmin)},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, _ := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusOK {
		t.Errorf("admin via ScopeAll: status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestDenyRuleBeatsGrantedLevel(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{
			Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner),
			Denied: map[string][]string{roledata.ScopeUsers: {testRule}},
		},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusForbidden {
		t.Errorf(msgStatusWant, rec.Code, http.StatusForbidden)
	}
	if got.called {
		t.Error("deny rule did not override the granted level")
	}
}

// A rule withholds one action, not the scope. Denying another action must
// leave this route reachable.
func TestUnrelatedDenyRuleDoesNotBlockScope(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{
			Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner),
			Denied: map[string][]string{
				roledata.ScopeUsers: {authz.RuleKey(roledata.ScopeUsers, "deleteuser")},
			},
		},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if !got.called {
		t.Error("a deny rule for a different action blocked this one")
	}
}

func TestRuleKeyMatchesDashboardFormat(t *testing.T) {
	if got, want := authz.RuleKey("applications", "deleteapplication"), "applications.deleteapplication.deny"; got != want {
		t.Errorf("RuleKey() = %q, want %q", got, want)
	}
	if got, want := authz.RuleKey("Applications", "DeleteApplication"), "applications.deleteapplication.deny"; got != want {
		t.Errorf("RuleKey() = %q, want %q", got, want)
	}
}

// The spoof guard is the whole reason handlers may trust X-User-ID.
func TestClientSuppliedUserIDIsOverwritten(t *testing.T) {
	resolver := stubResolver{
		userID: testUserID,
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner)},
	}
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)
	r.Header.Set(constants.HeaderUserID, spoofedUserID)
	r.Header.Set(constants.HeaderUsername, "attacker")
	r.Header.Set(constants.HeaderEmail, "attacker@example.com")

	_, got := serve(t, newTestConfig(resolver), r)

	if got.userID != testUserID {
		t.Errorf("forwarded user = %q, want %q (spoofed header honored)", got.userID, testUserID)
	}
}

func TestSpoofedHeadersStrippedOnDeniedRequest(t *testing.T) {
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderUserID, spoofedUserID)

	rec, got := serve(t, newTestConfig(stubResolver{}), r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("spoofed X-User-ID alone reached the handler")
	}
}

func TestPublicRouteSkipsAuthentication(t *testing.T) {
	rec, got := serve(t, newTestConfig(stubResolver{}), request(testPublicKey))

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if !got.called {
		t.Error("public route did not reach the handler; probes would fail")
	}
}

func TestPublicRouteStillStripsSpoofedHeaders(t *testing.T) {
	r := request(testPublicKey)
	r.Header.Set(constants.HeaderUserID, spoofedUserID)

	_, got := serve(t, newTestConfig(stubResolver{}), r)

	if got.userID != constants.EmptyString {
		t.Errorf("public route forwarded spoofed user %q", got.userID)
	}
}

func TestInternalRouteRequiresServiceToken(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(stubResolver{userID: testUserID}), r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("a user session reached an internal-only route")
	}
}

func TestValidServiceTokenAllowsInternalRoute(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderServiceToken, testServiceToken)

	rec, got := serve(t, newTestConfig(stubResolver{}), r)

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if !got.identity.Internal {
		t.Errorf("identity = %+v, want internal", got.identity)
	}
}

// A receiver no service calls has no verifier, so it refuses every service token, a valid one included.
func TestServiceTokenWithoutVerifierIsUnauthorized(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderServiceToken, testServiceToken)
	config := newTestConfig(stubResolver{})
	config.Services = nil

	rec, got := serve(t, config, r)

	if rec.Code != http.StatusUnauthorized || got.called {
		t.Errorf("status = %d, handler ran = %t, want 401 and no handler", rec.Code, got.called)
	}
}

func TestWrongServiceTokenIsUnauthorized(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderServiceToken, "svc-wrong")

	rec, got := serve(t, newTestConfig(stubResolver{}), r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("handler ran with a wrong service token")
	}
}

// A verified service is a peer only on the routes that list it: on any other its token is refused before the
// handler, so neither the user it names nor a guard's skip for a peer counts there. The refusal is logged without the token.
func TestServiceOutsideItsRoutesIsForbidden(t *testing.T) {
	cases := []struct {
		name, route, token, logged string
		want                       int
	}{
		{"its own route", testInternalKey, testServiceToken, "", http.StatusOK},
		{"a route two services share", testRouteKey, testPeerToken, "", http.StatusOK},
		{"a route of another service", testInternalKey, testPeerToken,
			`[WARNING] authz: refused service "discovery" on route "session:create", which doesn't list it as a caller` + "\n",
			http.StatusForbidden},
		{"a route no service calls", testAuthedKey, testServiceToken,
			`[WARNING] authz: refused service "auth" on route "permissions:get", which doesn't list it as a caller` + "\n",
			http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := request(c.route)
			r.Header.Set(constants.HeaderServiceToken, c.token)
			r.Header.Set(constants.HeaderUserID, testUserID)

			var rec *httptest.ResponseRecorder
			var got *captured
			out := captureStdout(t, func() { rec, got = serve(t, newTestConfig(stubResolver{}), r) })

			if rec.Code != c.want || got.called != (c.want == http.StatusOK) {
				t.Errorf("status = %d, handler ran = %t, want %d", rec.Code, got.called, c.want)
			}
			if !strings.HasSuffix(out, c.logged) || (c.logged == "") != (out == "") || strings.Contains(out, c.token) {
				t.Errorf("logged %q, want a line ending %q", out, c.logged)
			}
		})
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	func() {
		defer func() { os.Stdout = original }()
		fn()
	}()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A receiver that lists no callers refuses every service, a verified one included.
func TestServiceWithoutCallersIsForbidden(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderServiceToken, testServiceToken)
	config := newTestConfig(stubResolver{})
	config.Callers = nil

	rec, got := serve(t, config, r)

	if rec.Code != http.StatusForbidden || got.called {
		t.Errorf("status = %d, handler ran = %t, want 403 and no handler", rec.Code, got.called)
	}
}

// The services build the middleware with NewFromEnv, which looks both tables up by the routed pattern.
func TestNewFromEnvListsCallersByRoutedPattern(t *testing.T) {
	const endpoint restbase.Endpoint = "things"
	key := router.Key(restbase.Get, endpoint)
	middleware, err := authz.NewFromEnv(stubResolver{}, map[string]authz.Requirement{key: authz.Internal},
		stubServices{testServiceToken: testService, testPeerToken: testPeer}, map[string][]string{key: {testService}})
	if err != nil {
		t.Fatalf("NewFromEnv() error = %v", err)
	}
	routed := router.NewRouter([]router.Route{router.CreateRoute(restbase.Get, endpoint, func(http.ResponseWriter, *http.Request) {})})
	routed.Use(middleware)

	for token, want := range map[string]int{testServiceToken: http.StatusOK, testPeerToken: http.StatusForbidden} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, router.Pattern(endpoint), nil)
		r.Header.Set(constants.HeaderServiceToken, token)
		rec := httptest.NewRecorder()
		routed.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("token %q: "+msgStatusWant, token, rec.Code, want)
		}
	}
}

// A peer service acts on a user's behalf, so its claimed X-User-ID is honored
// only once the service token proves the caller is a peer.
func TestInternalCallerKeepsClaimedUserID(t *testing.T) {
	r := request(testInternalKey)
	r.Header.Set(constants.HeaderServiceToken, testServiceToken)
	r.Header.Set(constants.HeaderUserID, testUserID)

	_, got := serve(t, newTestConfig(stubResolver{}), r)

	if got.userID != testUserID {
		t.Errorf("forwarded user = %q, want %q", got.userID, testUserID)
	}
}

func TestServiceTokenBypassesScopeCheck(t *testing.T) {
	r := request(testRouteKey)
	r.Header.Set(constants.HeaderServiceToken, testServiceToken)

	rec, got := serve(t, newTestConfig(stubResolver{}), r)

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if !got.identity.Internal {
		t.Error("identity not marked internal on a scoped route")
	}
}

// A user with no scopes at all must still reach their own permissions and
// notifications, or a custom role that omits the users scope locks them out.
func TestAuthenticatedRouteNeedsNoScope(t *testing.T) {
	resolver := stubResolver{userID: testUserID, grants: authz.Grants{}}
	r := request(testAuthedKey)
	r.Header.Set(constants.HeaderSessionToken, testSessionToken)

	rec, got := serve(t, newTestConfig(resolver), r)

	if rec.Code != http.StatusOK {
		t.Errorf(msgStatusWant, rec.Code, http.StatusOK)
	}
	if got.identity.UserID != testUserID {
		t.Errorf("identity user = %q, want %q", got.identity.UserID, testUserID)
	}
}

func TestAuthenticatedRouteStillNeedsSession(t *testing.T) {
	rec, got := serve(t, newTestConfig(stubResolver{}), request(testAuthedKey))

	if rec.Code != http.StatusUnauthorized {
		t.Errorf(msgStatusWant, rec.Code, http.StatusUnauthorized)
	}
	if got.called {
		t.Error("authenticated route ran without a session")
	}
}

var allowsTests = []struct {
	name   string
	grants authz.Grants
	req    authz.Requirement
	want   bool
}{
	{
		name:   "no grants at all",
		grants: authz.Grants{},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelReadOnly},
		want:   false,
	},
	{
		name:   "unrelated scope only",
		grants: authz.Grants{Levels: levels(roledata.ScopeRoles, roledata.PermissionLevelAdmin)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelReadOnly},
		want:   false,
	},
	{
		name:   "exact level matches",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelContributor)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelContributor},
		want:   true,
	},
	{
		name:   "higher level covers lower",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelAdmin)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelReadOnly},
		want:   true,
	},
	{
		name:   "lower level does not cover higher",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelContributor)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelOwner},
		want:   false,
	},
	{
		name: "wildcard lifts a weaker exact scope",
		grants: authz.Grants{Levels: map[string]roledata.PermissionLevel{
			roledata.ScopeAll:   roledata.PermissionLevelAdmin,
			roledata.ScopeUsers: roledata.PermissionLevelReadOnly,
		}},
		req:  authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelOwner},
		want: true,
	},
	{
		name: "exact scope lifts a weaker wildcard",
		grants: authz.Grants{Levels: map[string]roledata.PermissionLevel{
			roledata.ScopeAll:   roledata.PermissionLevelReadOnly,
			roledata.ScopeUsers: roledata.PermissionLevelAdmin,
		}},
		req:  authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelOwner},
		want: true,
	},
	{
		name: "neither scope nor wildcard reaches the level",
		grants: authz.Grants{Levels: map[string]roledata.PermissionLevel{
			roledata.ScopeAll:   roledata.PermissionLevelReadOnly,
			roledata.ScopeUsers: roledata.PermissionLevelContributor,
		}},
		req:  authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelOwner},
		want: false,
	},
	{
		name: "deny rule still wins over a lifting wildcard",
		grants: authz.Grants{
			Levels: map[string]roledata.PermissionLevel{
				roledata.ScopeAll:   roledata.PermissionLevelAdmin,
				roledata.ScopeUsers: roledata.PermissionLevelReadOnly,
			},
			Denied: map[string][]string{roledata.ScopeUsers: {testRule}},
		},
		req: authz.Requirement{
			Scope:    roledata.ScopeUsers,
			MinLevel: roledata.PermissionLevelReadOnly,
			Rule:     testRule,
		},
		want: false,
	},
	{
		name:   "unknown granted level never allows",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevel("Superuser"))},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelReadOnly},
		want:   false,
	},
	{
		name:   "unknown required level never allows",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelAdmin)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevel("Bogus")},
		want:   false,
	},
	{
		name:   "empty required level never allows",
		grants: authz.Grants{Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelAdmin)},
		req:    authz.Requirement{Scope: roledata.ScopeUsers},
		want:   false,
	},
	{
		name: "deny rule on the wildcard scope blocks the action",
		grants: authz.Grants{
			Levels: levels(roledata.ScopeAll, roledata.PermissionLevelAdmin),
			Denied: map[string][]string{roledata.ScopeAll: {testRule}},
		},
		req: authz.Requirement{
			Scope:    roledata.ScopeUsers,
			MinLevel: roledata.PermissionLevelReadOnly,
			Rule:     testRule,
		},
		want: false,
	},
	{
		name: "deny rule is ignored when the route declares none",
		grants: authz.Grants{
			Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner),
			Denied: map[string][]string{roledata.ScopeUsers: {testRule}},
		},
		req:  authz.Requirement{Scope: roledata.ScopeUsers, MinLevel: roledata.PermissionLevelReadOnly},
		want: true,
	},
	{
		name: "deny rule for another scope does not apply",
		grants: authz.Grants{
			Levels: levels(roledata.ScopeUsers, roledata.PermissionLevelOwner),
			Denied: map[string][]string{roledata.ScopeRoles: {testRule}},
		},
		req: authz.Requirement{
			Scope:    roledata.ScopeUsers,
			MinLevel: roledata.PermissionLevelReadOnly,
			Rule:     testRule,
		},
		want: true,
	},
}

func TestAllows(t *testing.T) {
	for _, tt := range allowsTests {
		t.Run(tt.name, func(t *testing.T) {
			got := authz.Allows(authz.Identity{Grants: tt.grants}, tt.req)
			if got != tt.want {
				t.Errorf("authz.Allows() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMergeLevelKeepsStrongest(t *testing.T) {
	tests := []struct {
		name       string
		start      roledata.PermissionLevel
		candidate  roledata.PermissionLevel
		want       roledata.PermissionLevel
		startEmpty bool
	}{
		{
			name:       "first grant wins",
			candidate:  roledata.PermissionLevelReadOnly,
			want:       roledata.PermissionLevelReadOnly,
			startEmpty: true,
		},
		{
			name:      "stronger replaces",
			start:     roledata.PermissionLevelReadOnly,
			candidate: roledata.PermissionLevelOwner,
			want:      roledata.PermissionLevelOwner,
		},
		{
			name:      "weaker ignored",
			start:     roledata.PermissionLevelOwner,
			candidate: roledata.PermissionLevelReadOnly,
			want:      roledata.PermissionLevelOwner,
		},
		{
			name:      "unknown ignored",
			start:     roledata.PermissionLevelReadOnly,
			candidate: roledata.PermissionLevel("Nope"),
			want:      roledata.PermissionLevelReadOnly,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := map[string]roledata.PermissionLevel{}
			if !tt.startEmpty {
				got[roledata.ScopeUsers] = tt.start
			}

			authz.MergeLevel(got, roledata.ScopeUsers, tt.candidate)

			if got[roledata.ScopeUsers] != tt.want {
				t.Errorf("level = %q, want %q", got[roledata.ScopeUsers], tt.want)
			}
		})
	}
}

func TestMergeLevelSkipsUnknownOnEmptyMap(t *testing.T) {
	got := map[string]roledata.PermissionLevel{}

	authz.MergeLevel(got, roledata.ScopeUsers, roledata.PermissionLevel("Bogus"))

	if _, exists := got[roledata.ScopeUsers]; exists {
		t.Error("unknown level created a grant")
	}
}

func TestSessionEnded(t *testing.T) {
	tests := []struct {
		name     string
		resolver stubResolver
		token    string
		want     bool
	}{
		{name: "live session", resolver: stubResolver{userID: testUserID}, token: testSessionToken},
		{name: "deleted session", resolver: stubResolver{userID: testUserID}, token: "st-deleted", want: true},
		{name: "expired session", resolver: stubResolver{userErr: authz.ErrSessionExpired}, token: testSessionToken, want: true},
		{
			name:     "suspended account",
			resolver: stubResolver{userID: testUserID, grantsErr: authz.ErrUserSuspended},
			token:    testSessionToken,
			want:     true,
		},
		{name: "session backend outage", resolver: stubResolver{userErr: errStub}, token: testSessionToken},
		{name: "grants backend outage", resolver: stubResolver{userID: testUserID, grantsErr: errStub}, token: testSessionToken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := authz.SessionEnded(tt.resolver, tt.token); got != tt.want {
				t.Errorf("SessionEnded = %v, want %v", got, tt.want)
			}
		})
	}
}

// A route the install's mode turns off answers 403 with its code to every caller, before any identity check.
func TestDisabledRouteIsRefusedForEveryCaller(t *testing.T) {
	admin := stubResolver{userID: testUserID, grants: authz.Grants{Levels: levels(roledata.ScopeAll, roledata.PermissionLevelAdmin)}}
	tests := map[string]struct {
		route  string
		header string
		token  string
	}{
		"admin session on a scoped route":    {testRouteKey, constants.HeaderSessionToken, testSessionToken},
		"service token on an internal route": {testInternalKey, constants.HeaderServiceToken, testServiceToken},
		"anonymous on a public route":        {testPublicKey, constants.HeaderSessionToken, constants.EmptyString},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			config := newTestConfig(admin)
			requirement := config.Requirements[tc.route]
			requirement.Disabled = authz.DisabledProtectionPlans
			config.Requirements[tc.route] = requirement
			r := request(tc.route)
			if tc.token != constants.EmptyString {
				r.Header.Set(tc.header, tc.token)
			}

			rec, got := serve(t, config, r)

			var body struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if rec.Code != http.StatusForbidden || body.Code != authz.DisabledProtectionPlans {
				t.Errorf("status = %d, code = %q, want %d and %q", rec.Code, body.Code, http.StatusForbidden, authz.DisabledProtectionPlans)
			}
			if got.called {
				t.Error("a disabled route reached the handler")
			}
		})
	}
}
