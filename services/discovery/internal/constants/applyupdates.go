package constants

import "time"

const (
	LoggerPrefixApplyUpdates = "ApplicationUpdates: "
	EnvApplyWorkers          = "APPLICATION_APPLY_WORKERS"
	ApplyWorkerCount         = 8
	ApplyWorkerQueueSize     = 32
	ApplyReadBatch           = 64
	ApplyAttempts            = 3
	ApplyRetryDelay          = 5 * time.Second
	ApplyPollInterval        = time.Second
	ApplyReclaimInterval     = 10 * time.Second
	// Longer than an entry waits behind a full worker queue in normal running, so a live replica rarely loses one.
	ApplyReclaimMinIdle = 90 * time.Second
	ApplyDrainTimeout   = 20 * time.Second
	UpdateRetention     = 24 * time.Hour
	// Outlives every entry older than the one it names, which UpdateRetention trims.
	AppliedMarkerTTL    = UpdateRetention + time.Hour
	AppliedMarkerPrefix = "apps:applied:"
)

const (
	WarnApplyDrainTimeout  = "apply workers did not drain in time, unacked updates will be redelivered"
	ErrUpdateStream        = "application updates: stream: %v"
	ErrUpdateGroup         = "application updates: consumer group: %v"
	ErrUpdateDropped       = "application update %s dropped: %v"
	ErrUpdateFailed        = "application %s: update %s failed (attempt %d/%d): %v"
	ErrUpdateRefused       = "exporter answered %d: %s"
	ErrUpdatePanicked      = "apply panicked: %v"
	ErrUpdateEntryUnsigned = "unsigned or altered entry"
	ErrUpdateMalformed     = "malformed entry"
	LogUpdateApplied       = "application %s: update %s applied"
	LogUpdateSuperseded    = "application %s: update %s skipped, a newer one is applied"
)
