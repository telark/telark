package config

import (
	"time"

	"github.com/telark/telark/services/auth/internal/constants"
)

type CleanupConfig struct {
	ReconcileTick         time.Duration
	ReconcilePassDeadline time.Duration
	WorkersPerType        int
	StreamMaxLen          int64
	SweeperInterval       time.Duration
	JobMaxAttempts        int
	DedupTTL              time.Duration
	XClaimMinIdle         time.Duration
	ListTimeout           time.Duration
	PatchTimeout          time.Duration
	MaxConcurrentPatches  int
	BackoffInitial        time.Duration
	BackoffMax            time.Duration
}

func LoadCleanupConfig() CleanupConfig {
	return CleanupConfig{
		ReconcileTick:         constants.ReconcileTickSeconds * time.Second,
		ReconcilePassDeadline: constants.ReconcilePassDeadlineSeconds * time.Second,
		WorkersPerType: int(positiveOrDefault(constants.EnvCleanupWorkersPerType,
			constants.DefaultCleanupWorkersPerType)),
		StreamMaxLen:         constants.CleanupStreamMaxLen,
		SweeperInterval:      constants.CleanupSweeperIntervalSeconds * time.Second,
		JobMaxAttempts:       constants.CleanupJobMaxAttempts,
		DedupTTL:             constants.CleanupDedupTTLSeconds * time.Second,
		XClaimMinIdle:        constants.CleanupXClaimMinIdleSeconds * time.Second,
		ListTimeout:          constants.CleanupListTimeoutSeconds * time.Second,
		PatchTimeout:         constants.CleanupPatchTimeoutSeconds * time.Second,
		MaxConcurrentPatches: constants.CleanupMaxConcurrentPatches,
		BackoffInitial:       constants.CleanupBackoffInitialSeconds * time.Second,
		BackoffMax:           constants.CleanupBackoffMaxSeconds * time.Second,
	}
}
