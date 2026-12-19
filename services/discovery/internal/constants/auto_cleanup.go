package constants

import "time"

const (
	EnvAutoCleanupEnabled          = "DISCOVERY_AUTO_CLEANUP_ENABLED"
	EnvAutoCleanupDeleteEnabled    = "DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED"
	EnvAutoCleanupCycleIntervalSec = "DISCOVERY_AUTO_CLEANUP_CYCLE_INTERVAL_SEC"
)

const (
	DefaultAutoCleanupEnabled       = false
	DefaultAutoCleanupDeleteEnabled = false
	DefaultAutoCleanupCycleInterval = 5 * time.Minute
	AutoCleanupEmptyCyclesRequired  = 2
	AutoCleanupGracePeriod          = 0
)

const (
	KeyPrefixAutoCleanupEmptyStreak = "cleanup:empty_streak:"
	KeyPrefixAutoCleanupInflight    = "cleanup:auto:inflight:"
)

const (
	RailResourcesEmpty     = "resources_empty"
	RailNamespaceExists    = "namespace_exists"
	RailNamespaceIncluded  = "namespace_included"
	RailNoActiveRollback   = "no_active_rollback"
	RailNoAppLock          = "no_app_lock"
	RailNoCoalesceBuffer   = "no_coalesce_buffer"
	RailNoGenerationLock   = "no_generation_lock"
	RailNoAnalyzerInflight = "no_analyzer_inflight"
	RailSustainedAbsence   = "sustained_absence"
	RailGracePeriod        = "grace_period"
	RailCleanupCooldown    = "cleanup_cooldown"
)

const (
	AutoCleanupInflightTTLBuffer = 30 * time.Second
	AutoCleanupRailReadTimeout   = 5 * time.Second
)
