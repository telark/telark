package writes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/rest/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/routes"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	clusterPath     = configPath + "/cluster"
	clusterVersion  = "v1.37.0"
	clusterBody     = `{"spec":{"cluster":{"version":"` + clusterVersion + `"}},"metadata":{"resourceVersion":"1"}}`
	oidcBody        = `{"spec":{"oidc":{"enabled":true}}}`
	registerBody    = `{"spec":{"selfRegistration":{"enabled":true}}}`
	clusterOIDCBody = `{"spec":{"cluster":{"version":"` + clusterVersion + `"},"oidc":{"enabled":true}}}`
)

// Stands in for the TokenReview: a token is the name of the service it belongs to.
type tokenIsService struct{}

func (tokenIsService) ServiceForToken(_ context.Context, token string) (string, error) {
	return token, nil
}

type noSessions struct{}

func (noSessions) UserIDForToken(string) (string, error) { return "", errors.New("no session") }

func (noSessions) GrantsForUser(string) (xauthz.Grants, error) { return xauthz.Grants{}, nil }

// The real routes under the real requirements and capability map, so a verdict is the one production gives.
func guardedConfigRouter(t *testing.T) http.Handler {
	t.Helper()
	middleware, err := xauthz.New(xauthz.Config{
		Resolver:     noSessions{},
		Requirements: authz.Requirements(),
		RouteKey:     router.KeyFromRequest,
		Services:     tokenIsService{},
		Callers:      authz.Callers(),
	})
	if err != nil {
		t.Fatal(err)
	}
	optimizer := performance.NewOptimizer(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}))
	t.Cleanup(optimizer.Close)
	rt := router.NewRouter(routes.InitRoutes(optimizer, nil))
	rt.Use(middleware)
	return rt
}

// Discovery's token changed who can sign in while PATCH config listed it. It now writes the cluster version
// through a route of its own, and neither service's token reaches the other's fields through either route.
func TestConfigRoutesKeepEachServiceToItsOwnFields(t *testing.T) {
	tests := []struct {
		name, service, path, body string
		want                      int
	}{
		{"discovery, oidc on config", dataconstants.ServiceDiscovery, configPath, oidcBody, http.StatusForbidden},
		{"discovery, cluster on config", dataconstants.ServiceDiscovery, configPath, clusterBody, http.StatusForbidden},
		{"discovery, oidc on the cluster route", dataconstants.ServiceDiscovery, clusterPath, oidcBody, http.StatusForbidden},
		{"discovery, oidc beside cluster", dataconstants.ServiceDiscovery, clusterPath, clusterOIDCBody, http.StatusForbidden},
		{"discovery, cluster on the cluster route", dataconstants.ServiceDiscovery, clusterPath, clusterBody, http.StatusOK},
		{"auth, cluster on the cluster route", dataconstants.ServiceAuth, clusterPath, clusterBody, http.StatusForbidden},
		{"auth, cluster on config", dataconstants.ServiceAuth, configPath, clusterBody, http.StatusForbidden},
		{"auth, self-registration on config", dataconstants.ServiceAuth, configPath, registerBody, http.StatusOK},
		{"the notifier, cluster on the cluster route", dataconstants.ServiceNotifier, clusterPath, clusterBody, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, defaultConfig())
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, tt.path, strings.NewReader(tt.body))
			r.Header.Set(dataconstants.HeaderServiceToken, tt.service)
			w := httptest.NewRecorder()
			guardedConfigRouter(t).ServeHTTP(w, r)

			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d, body %s", w.Code, tt.want, w.Body.String())
			}
			if got := writes(t, client); tt.want != http.StatusOK && len(got) != constants.DefaultInitValue {
				t.Fatalf("a refused patch wrote %v", got)
			}
		})
	}
}

// The cluster view key is a status field: the route writes it to the subresource and nowhere else.
func TestClusterRouteWritesTheStatus(t *testing.T) {
	client := installFake(t, defaultConfig())
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, clusterPath, strings.NewReader(clusterBody))
	r.Header.Set(dataconstants.HeaderServiceToken, dataconstants.ServiceDiscovery)
	w := httptest.NewRecorder()
	guardedConfigRouter(t).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}

	var statusWrites int
	for _, got := range writes(t, client) {
		if got.subresource != subStatus {
			if section(got, keySpec) != nil {
				t.Errorf("the cluster route wrote the spec: %v", got.body)
			}
			continue
		}
		statusWrites++
		if version, _, _ := unstructured.NestedString(got.body, keyStatus, keyCluster, keyVersion); version != clusterVersion {
			t.Errorf("status patch = %v, want cluster.version %s", got.body, clusterVersion)
		}
	}
	if statusWrites != constants.DefaultIncrementValue {
		t.Errorf("status writes = %d, want one", statusWrites)
	}
	kept := stored(t, client, v1alpha1.TelarkConfigMetadata, v1alpha1.TelarkConfigSingleton)
	if version, _, _ := unstructured.NestedString(kept.Object, keyStatus, keyCluster, keyVersion); version != clusterVersion {
		t.Errorf("stored status.cluster.version = %q, want %s", version, clusterVersion)
	}
}
