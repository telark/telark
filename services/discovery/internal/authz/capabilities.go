package authz

import (
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/base"
	applicationeps "github.com/telark/telark/internal/rest/endpoints/applications"
	imageseps "github.com/telark/telark/internal/rest/endpoints/images"
	"github.com/telark/telark/internal/rest/router"
)

// The notifier resets an application whose delete event it consumed, and a replica forwards a reset to the
// leader. The registry reader asks what to read and reports it. A service token is refused on every other route.
func Callers() map[string][]string {
	return map[string][]string{
		router.Key(base.Post, applicationeps.ResetApplication): {dataconstants.ServiceDiscovery, dataconstants.ServiceNotifier},
		router.Key(base.Get, imageseps.RegistryWork):           {dataconstants.ServiceRegistry},
		router.Key(base.Post, imageseps.RegistryResults):       {dataconstants.ServiceRegistry},
	}
}
