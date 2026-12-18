package config

import (
	"testing"
	"time"

	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

// With no environment overrides every loader falls back to its compiled default,
// which walks the fallback branch of each env helper.
func TestLoadersUseDefaults(t *testing.T) {
	testutil.Equal(t, "auto-cleanup", config.LoadAutoCleanupConfig(), config.AutoCleanupConfig{
		Enabled:             constants.DefaultAutoCleanupEnabled,
		DeleteEnabled:       constants.DefaultAutoCleanupDeleteEnabled,
		CycleInterval:       constants.DefaultAutoCleanupCycleInterval,
		EmptyCyclesRequired: constants.AutoCleanupEmptyCyclesRequired,
		GracePeriod:         constants.AutoCleanupGracePeriod,
	})
	if len(config.SnapshotScopes()) == constants.DefaultInitValue || config.DefaultSnapshotScope() == "" {
		t.Error("snapshot scopes must be defined")
	}
	config.ApplyKubernetesRESTRateLimit()
}

// A valid override is parsed and applied, exercising the parse-success branch of
// the int64/duration/bool/allow-zero env helpers.
func TestLoadersParseOverrides(t *testing.T) {
	t.Setenv(constants.EnvAutoCleanupEnabled, "true")
	t.Setenv(constants.EnvAutoCleanupCycleIntervalSec, "30")
	ac := config.LoadAutoCleanupConfig()
	testutil.Equal(t, "enabled", ac.Enabled, true)
	testutil.Equal(t, "cycle interval", ac.CycleInterval, 30*time.Second)
}

// A malformed or negative override is rejected and the loader keeps its default, matching the
// no-override result.
func TestLoadersRejectGarbage(t *testing.T) {
	defaultEnabled := config.LoadAutoCleanupConfig().Enabled
	t.Setenv(constants.EnvAutoCleanupEnabled, "not-a-bool")
	testutil.Equal(t, "bad bool falls back", config.LoadAutoCleanupConfig().Enabled, defaultEnabled)

	t.Setenv(constants.EnvAutoCleanupCycleIntervalSec, "-5")
	testutil.Equal(t, "negative duration falls back", config.LoadAutoCleanupConfig().CycleInterval, constants.DefaultAutoCleanupCycleInterval)
}
