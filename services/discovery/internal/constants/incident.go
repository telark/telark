package constants

import "time"

const (
	KeyPrefixIncidentState        = "incident:state:"
	IncidentStateValueIncident    = "incident"
	IncidentStateValueHealthy     = "healthy"
	SnapshotWriteMaxAttempts      = 5
	SnapshotWriteRetryIntervalSec = 2
	IncidentStateTTL              = 24 * time.Hour
)
