package status

import (
	statuseps "github.com/telark/telark/internal/api/endpoints/status"
	"github.com/telark/telark/internal/api/server"
	"github.com/telark/telark/services/auth/internal/constants"
)

// One handler serves all three probes: health and liveness always succeed, and
// readiness runs the check. auth has no readiness gate, so it is always ready.
var ProbeHandler = server.NewProbeHandler(
	string(statuseps.ReadinessCheck),
	nil,
	server.Messages{
		Ready:    constants.HealthMessageHealthy,
		NotReady: constants.HealthMessageNotReady,
	},
)
