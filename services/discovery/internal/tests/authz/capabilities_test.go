package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/base"
	applicationeps "github.com/telark/telark/internal/rest/endpoints/applications"
	imageseps "github.com/telark/telark/internal/rest/endpoints/images"
	"github.com/telark/telark/internal/rest/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/authz"
)

const (
	routeHeader      = "X-Test-Route"
	tokenOfNotifier  = "token-of-notifier"
	tokenOfDiscovery = "token-of-discovery"
	tokenOfAuth      = "token-of-auth"
	tokenOfRegistry  = "token-of-registry"
)

type tokenServices map[string]string

func (s tokenServices) ServiceForToken(_ context.Context, token string) (string, error) {
	if service, found := s[token]; found {
		return service, nil
	}
	return dataconstants.EmptyString, xauthz.ErrServiceTokenInvalid
}

// The notifier and another replica reach the reset and the registry reader its two routes, nothing else: a verified service on any other route,
// and a service this one never listed, are refused before the handler.
func TestServicesReachOnlyTheReset(t *testing.T) {
	reset := router.Key(base.Post, applicationeps.ResetApplication)
	rollback := router.Key(base.Post, applicationeps.TriggerRollback)
	work, results := router.Key(base.Get, imageseps.RegistryWork), router.Key(base.Post, imageseps.RegistryResults)
	middleware, err := xauthz.New(xauthz.Config{
		Resolver:     authz.NewResolver(),
		Requirements: authz.Requirements(),
		RouteKey:     func(r *http.Request) string { return r.Header.Get(routeHeader) },
		Services: tokenServices{
			tokenOfNotifier: dataconstants.ServiceNotifier, tokenOfDiscovery: dataconstants.ServiceDiscovery,
			tokenOfAuth: dataconstants.ServiceAuth, tokenOfRegistry: dataconstants.ServiceRegistry,
		},
		Callers: authz.Callers(),
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, token, route string
		want               int
	}{
		{"the notifier resets", tokenOfNotifier, reset, http.StatusOK},
		{"a replica forwards a reset", tokenOfDiscovery, reset, http.StatusOK},
		{"the notifier rolls back", tokenOfNotifier, rollback, http.StatusForbidden},
		{"auth resets", tokenOfAuth, reset, http.StatusForbidden},
		{"the registry reader asks for work", tokenOfRegistry, work, http.StatusOK},
		{"the registry reader reports", tokenOfRegistry, results, http.StatusOK},
		{"the registry reader resets", tokenOfRegistry, reset, http.StatusForbidden},
		{"the notifier reports registry results", tokenOfNotifier, results, http.StatusForbidden},
		{"a replica asks for registry work", tokenOfDiscovery, work, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			r.Header.Set(routeHeader, c.route)
			r.Header.Set(dataconstants.HeaderServiceToken, c.token)
			rec := httptest.NewRecorder()
			middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, r)
			if rec.Code != c.want {
				t.Errorf("status = %d, want %d", rec.Code, c.want)
			}
		})
	}

	for key := range authz.Callers() {
		if _, found := authz.Requirements()[key]; !found {
			t.Errorf("callers of %q match no route requirement", key)
		}
	}
}
