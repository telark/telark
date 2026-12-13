package authz

import (
	"slices"
	"strings"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/base"
	authendpoints "github.com/telark/telark/internal/rest/endpoints/auth"
	configendpoints "github.com/telark/telark/internal/rest/endpoints/config"
	userendpoints "github.com/telark/telark/internal/rest/endpoints/users"
	"github.com/telark/telark/internal/rest/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
)

// Internal routes no service calls any more: with no caller they answer nobody. A route added here
// instead of to the capability map is a route to delete.
var callerless = []string{
	router.Key(base.Get, userendpoints.GetUserByUsername),
	router.Key(base.Patch, authendpoints.PatchSelfSession),
}

// An Internal route without a caller is unreachable, so a new one must name the services that call it.
func TestEveryInternalRouteHasACaller(t *testing.T) {
	callers := authz.Callers()
	for key, requirement := range authz.Requirements() {
		if requirement.Access != xauthz.AccessInternal {
			continue
		}
		if _, listed := callers[key]; listed == slices.Contains(callerless, key) {
			t.Errorf("internal route %q: callers = %v, known as callerless = %t", key, callers[key], !listed)
		}
	}
}

// A stale key grants nothing and hides a typo, and a service the chart never lists can't call.
func TestCallersNameRealRoutesAndServices(t *testing.T) {
	services := []string{
		dataconstants.ServiceAuth, dataconstants.ServiceDiscovery,
		dataconstants.ServiceNotifier, dataconstants.ServiceAnalyzer,
	}
	requirements := authz.Requirements()
	for key, listed := range authz.Callers() {
		if _, found := requirements[key]; !found {
			t.Errorf("callers of %q match no route requirement", key)
		}
		for _, service := range listed {
			if !slices.Contains(services, service) {
				t.Errorf("route %q lists the unknown service %q", key, service)
			}
		}
		if unique := slices.Compact(slices.Sorted(slices.Values(listed))); len(unique) != len(listed) {
			t.Errorf("route %q lists a service twice: %v", key, listed)
		}
	}
}

// The analyzer runs a model over cluster data, so its token only reads, and an Internal route that mints or
// moves a credential (sessions, passkeys, the bootstrap anchor, auth requests) answers auth alone.
func TestAnalyzerOnlyReadsAndCredentialRoutesAnswerAuthAlone(t *testing.T) {
	requirements := authz.Requirements()
	for key, listed := range authz.Callers() {
		if slices.Contains(listed, dataconstants.ServiceAnalyzer) && !strings.HasPrefix(key, string(base.Get)+" ") {
			t.Errorf("the analyzer is listed on the write route %q", key)
		}
		credential := strings.Contains(key, "/auth/") || strings.Contains(key, "/bootstrap/")
		if credential && requirements[key].Access == xauthz.AccessInternal && !slices.Equal(listed, []string{dataconstants.ServiceAuth}) {
			t.Errorf("credential route %q lists %v, want auth alone", key, listed)
		}
	}
}

// The config guards can't tell one service's token from another's: each lets a service write the keys of the one
// service its route lists, so a second service on either route would write them too.
func TestEachConfigWriteAnswersOneService(t *testing.T) {
	callers := authz.Callers()
	for endpoint, service := range map[base.Endpoint]string{
		configendpoints.PatchConfig:  dataconstants.ServiceAuth,
		configendpoints.PatchCluster: dataconstants.ServiceDiscovery,
	} {
		key := router.Key(base.Patch, endpoint)
		if listed := callers[key]; !slices.Equal(listed, []string{service}) {
			t.Errorf("route %q lists %v, want %s alone", key, listed, service)
		}
	}
}
