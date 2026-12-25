package writes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/internal/api/response"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	confighandler "github.com/telark/telark/services/exporter/internal/handlers/config"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
)

const (
	outOfRangeBody   = `{"snapshots":{"maxPerApp":101}}`
	badNamespaceBody = `{"excludedNamespaces":["Bad_NS"]}`
	configDenied     = "you do not have permission to change this setting"
	maxPerAppRange   = "snapshots.maxPerApp must be between 1 and 100"
)

func patchHandlerAs(t *testing.T, handler http.HandlerFunc, identity xauthz.Identity, body string) *httptest.ResponseRecorder {
	t.Helper()
	return serveOn(t, handler, identity, http.MethodPatch, configPath, body)
}

// A caller the guard refuses learns nothing about the body: its 403 comes before the 400 the body would earn.
func TestConfigGuardsRefuseBeforeValidation(t *testing.T) {
	viewer := xauthz.Identity{UserID: callerID}
	service := xauthz.Identity{Internal: true}
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		identity xauthz.Identity
		body     string
	}{
		{"config, an ungranted user, out of range", confighandler.PatchConfig(), viewer, outOfRangeBody},
		{"config, an ungranted user, a bad namespace", confighandler.PatchConfig(), viewer, badNamespaceBody},
		{"config, an ungranted user, an unknown key", confighandler.PatchConfig(), viewer, `{"foo":1}`},
		{"config, a service, an unknown key", confighandler.PatchConfig(), service, `{"oidc":{"enabled":true},"foo":1}`},
		{"cluster, an admin, out of range", confighandler.PatchCluster(), adminCaller(), outOfRangeBody},
		{"cluster, a service, a bad namespace", confighandler.PatchCluster(), service,
			`{"cluster":{"version":"` + clusterVersion + `"},"excludedNamespaces":["Bad_NS"]}`},
		{"cluster, a service, an unknown key", confighandler.PatchCluster(), service,
			`{"cluster":{"version":"` + clusterVersion + `"},"foo":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, defaultConfig())
			expectMessage(t, tt.name, patchHandlerAs(t, tt.handler, tt.identity, tt.body), http.StatusForbidden, configDenied)
			if got := writes(t, client); len(got) != constants.DefaultInitValue {
				t.Fatalf("a refused patch wrote %v", got)
			}
		})
	}
}

// A caller allowed to write gets 400 naming the field, before anything reaches the cluster.
func TestPatchConfigNamesTheInvalidField(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"a namespace outside the DNS label rule", badNamespaceBody, "excludedNamespaces contains characters that are not allowed"},
		{"maxPerApp above the range", outOfRangeBody, maxPerAppRange},
		{"maxPerApp below the range", `{"spec":{"snapshots":{"maxPerApp":0}}}`, maxPerAppRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, defaultConfig())
			w := patchHandlerAs(t, confighandler.PatchConfig(), adminCaller(), tt.body)
			expectMessage(t, tt.name, w, http.StatusBadRequest, tt.want)
			var body response.GenericResponse
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Operation != string(response.OperationError) {
				t.Fatalf("operation = %q (%v), want %q", body.Operation, err, response.OperationError)
			}
			if got := writes(t, client); len(got) != constants.DefaultInitValue {
				t.Fatalf("a refused patch wrote %v", got)
			}
		})
	}
}

// At the handler a service is any Internal identity: the route's capability map is what keeps it to discovery.
func TestPatchClusterTakesOnlyTheClusterKeyFromAService(t *testing.T) {
	discovery := xauthz.Identity{Internal: true}
	tests := []struct {
		name     string
		identity xauthz.Identity
		body     string
		want     int
	}{
		{"discovery, cluster only", discovery, clusterBody, http.StatusOK},
		{"discovery, oidc", discovery, oidcBody, http.StatusForbidden},
		{"discovery, oidc beside cluster", discovery, clusterOIDCBody, http.StatusForbidden},
		{"discovery, snapshots", discovery, `{"snapshots":{"maxPerApp":3}}`, http.StatusForbidden},
		{"an admin session, cluster only", adminCaller(), clusterBody, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, defaultConfig())
			w := patchHandlerAs(t, confighandler.PatchCluster(), tt.identity, tt.body)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d, body %s", w.Code, tt.want, w.Body.String())
			}
			if wrote := len(writes(t, client)) != constants.DefaultInitValue; wrote != (tt.want == http.StatusOK) {
				t.Fatalf("status %d, wrote = %v", w.Code, wrote)
			}
		})
	}
}

func rbacMode(t *testing.T, on bool) {
	t.Helper()
	t.Setenv(constants.RBACEnabledEnv, strconv.FormatBool(on))
	if err := envmanager.InitRBACEnabled(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		t.Setenv(constants.RBACEnabledEnv, strconv.FormatBool(false))
		_ = envmanager.InitRBACEnabled()
	})
}

// Single-admin mode grants no read of the trust Secret, so a patch without the JWK never asks for it.
func TestPatchConfigSkipsTheTrustSecretInSingleAdminMode(t *testing.T) {
	for _, on := range []bool{false, true} {
		t.Run("rbac "+strconv.FormatBool(on), func(t *testing.T) {
			rbacMode(t, on)
			client := installFake(t, defaultConfig(), trustSecret(oldJWK))
			w := patchHandlerAs(t, confighandler.PatchConfig(), adminCaller(), `{"snapshots":{"maxPerApp":3}}`)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
			}
			read := false
			for _, action := range client.Actions() {
				read = read || (action.GetVerb() == "get" && action.GetResource() == secretGVR)
			}
			if read != on {
				t.Fatalf("trust Secret read = %v, want %v", read, on)
			}
		})
	}
}

// Single-admin mode renders no OIDC trust Secret, so a JWK patch is refused before anything is written.
func TestPatchConfigRefusesTheGoogleJWKInSingleAdminMode(t *testing.T) {
	for _, value := range []string{jwk, ""} {
		t.Run("jwk "+strconv.Quote(value), func(t *testing.T) {
			rbacMode(t, false)
			client := installFake(t, defaultConfig(), trustSecret(oldJWK))
			w := serveOn(t, http.HandlerFunc(confighandler.PatchConfig()), xauthz.Identity{Internal: true}, http.MethodPatch, configPath,
				`{"oidc":{"enabled":true,"`+telarkconfig.OIDCSecretKey+`":`+jsonString(t, value)+`}}`)
			var body response.RefusalResponse
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Code != xauthz.DisabledRBAC {
				t.Fatalf("code = %q (%v), want %q", body.Code, err, xauthz.DisabledRBAC)
			}
			expectMessage(t, t.Name(), w, http.StatusForbidden, "this feature is turned off on this install")
			if got := writes(t, client); len(got) != constants.DefaultInitValue {
				t.Fatalf("a refused patch wrote %v", got)
			}
		})
	}
}
