package authz

import (
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	applicationeps "github.com/telark/telark/internal/api/endpoints/applications"
	imageseps "github.com/telark/telark/internal/api/endpoints/images"
	"github.com/telark/telark/internal/api/router"
)

// A replica forwards a reset to the leader. The registry reader asks what to read and which pulls to answer, and
// reports. A service token is refused on every other route.
func Callers() map[string][]string {
	return map[string][]string{
		router.Key(base.Post, applicationeps.ResetApplication): {constants.ServiceDiscovery},
		router.Key(base.Get, imageseps.RegistryWork):           {constants.ServiceRegistry},
		router.Key(base.Post, imageseps.RegistryResults):       {constants.ServiceRegistry},
		router.Key(base.Get, imageseps.RegistryPulls):          {constants.ServiceRegistry},
	}
}
