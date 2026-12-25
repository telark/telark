package authz

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	autheps "github.com/telark/telark/internal/api/endpoints/auth"
	"github.com/telark/telark/internal/api/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/auth/internal/authz"
	authhandler "github.com/telark/telark/services/auth/internal/handlers/auth"
)

type noSessions struct{}

func (noSessions) UserIDForToken(string) (string, error)       { return "", xauthz.ErrNotFound }
func (noSessions) GrantsForUser(string) (xauthz.Grants, error) { return xauthz.Grants{}, nil }

// Two session cookies count as no session: logout, a Public route, still runs and clears the host-only cookie, so it
// stays the way out, and a route that needs a session answers 401 with the code the dashboard explains.
func TestDuplicateSessionCookies(t *testing.T) {
	middleware, err := xauthz.New(xauthz.Config{Resolver: noSessions{}, Requirements: authz.Requirements(true),
		RouteKey: router.KeyFromRequest})
	if err != nil {
		t.Fatal(err)
	}
	reached := false
	rt := router.NewRouter([]router.Route{
		router.CreateRoute(base.Post, autheps.Logout, authhandler.Logout),
		router.CreateRoute(base.Get, autheps.GetMyPermissions, func(http.ResponseWriter, *http.Request) { reached = true }),
	})
	rt.Use(middleware)
	send := func(method string, endpoint base.Endpoint) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, router.Pattern(endpoint), nil)
		r.Header.Set(constants.HeaderRequestedWith, "XMLHttpRequest")
		for _, value := range []string{"real", "planted"} {
			r.AddCookie(&http.Cookie{Name: constants.CookieSession, Value: value, Secure: true, HttpOnly: true,
				SameSite: http.SameSiteStrictMode})
		}
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, r)
		return rec
	}
	logout := send(http.MethodPost, autheps.Logout)
	cleared := slices.ContainsFunc(logout.Result().Cookies(), func(c *http.Cookie) bool {
		return c.Name == constants.CookieSession && c.MaxAge < 0
	})
	if logout.Code != http.StatusOK || !cleared {
		t.Fatalf("logout = %d, cookies %+v, want 200 clearing %s", logout.Code, logout.Result().Cookies(), constants.CookieSession)
	}
	permissions := send(http.MethodGet, autheps.GetMyPermissions)
	if permissions.Code != http.StatusUnauthorized || reached || !strings.Contains(permissions.Body.String(), "session_cookie_duplicate") {
		t.Fatalf("permissions = %d %s, reached %v, want 401 session_cookie_duplicate", permissions.Code, permissions.Body.String(), reached)
	}
}
