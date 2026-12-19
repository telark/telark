package config

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	retiredSelfRegEnv = "SELF_REGISTRATION_ENABLED"
	customTTLSec      = "900"
	customTTL         = 15 * time.Minute
	defaultWait       = 24 * time.Hour
	sixHours          = "6"
	sixHourWait       = 6 * time.Hour
	noHours           = "0"
)

// The bootstrap admin is one email, normalized (trimmed + lowercased), and
// IsBootstrapAdmin matches it case-insensitively; a comma list is not split.
func TestLoadBootstrapConfig(t *testing.T) {
	cases := []struct {
		name    string
		admin   string
		selfReg string
		wantErr bool
		isAdmin bool
	}{
		{"admin", " A@x.com ", constants.EmptyString, false, true},
		{"list is one unmatched value", "a@x.com,b@x.com", constants.EmptyString, false, false},
		{"no admin is invalid", constants.EmptyString, constants.EmptyString, true, false},
		{"no admin with the retired switch on is invalid", constants.EmptyString, "true", true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(constants.EnvBootstrapAdmin, c.admin)
			t.Setenv(retiredSelfRegEnv, c.selfReg)

			_, err := config.LoadBootstrapConfig()
			if (err != nil) != c.wantErr {
				t.Fatalf("LoadBootstrapConfig err = %v, wantErr %v", err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			if config.IsBootstrapAdmin("A@X.COM") != c.isAdmin {
				t.Fatalf("IsBootstrapAdmin = %v, want %v", config.IsBootstrapAdmin("A@X.COM"), c.isAdmin)
			}
		})
	}
}

// A never-loaded bootstrap config must fail safe: no admin.
func TestBootstrapDefaultsWhenUnloaded(t *testing.T) {
	// A prior subtest may have loaded config; this only asserts the accessor does
	// not panic and returns a boolean, exercising the nil-safe branch.
	if config.IsBootstrapAdmin("nobody@x.com") || config.IsBootstrapAdmin(constants.EmptyString) {
		t.Fatal("unlisted email reported as bootstrap admin")
	}
}

// An invite link lives an hour unless the chart sets ENROLL_INVITE_TTL_SEC; anything but
// a positive number keeps the hour, since a zero TTL would never expire.
func TestEnrollInviteTTL(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{"default", constants.EmptyString, time.Hour},
		{"chart value", customTTLSec, customTTL},
		{"zero keeps the default", "0", time.Hour},
		{"garbage keeps the default", "soon", time.Hour},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(constants.EnvEnrollInviteTTLSec, c.value)
			testutil.Equal(t, "invite TTL", config.EnrollInviteTTL(), c.want)
		})
	}
}

// The sign-in limits take a positive count and the hops zero or more; anything else keeps the default.
func TestRateLimitConfig(t *testing.T) {
	const chartValue = 2
	cases := []struct {
		name      string
		value     string
		perClient int64
		global    int64
		hops      int
	}{
		{"defaults", constants.EmptyString, constants.DefaultRateLimitPerClient, constants.DefaultRateLimitGlobal,
			constants.DefaultRateLimitTrustedHops},
		{"chart values", strconv.Itoa(chartValue), chartValue, chartValue, chartValue},
		{"zero", strconv.Itoa(constants.DefaultInitValue), constants.DefaultRateLimitPerClient, constants.DefaultRateLimitGlobal,
			constants.DefaultInitValue},
		{"negative", "-1", constants.DefaultRateLimitPerClient, constants.DefaultRateLimitGlobal,
			constants.DefaultRateLimitTrustedHops},
		{"garbage", "many", constants.DefaultRateLimitPerClient, constants.DefaultRateLimitGlobal,
			constants.DefaultRateLimitTrustedHops},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(constants.EnvRateLimitPerClient, c.value)
			t.Setenv(constants.EnvRateLimitGlobal, c.value)
			t.Setenv(constants.EnvRateLimitTrustedHops, c.value)
			testutil.Equal(t, "per client", config.RateLimitPerClient(), c.perClient)
			testutil.Equal(t, "global", config.RateLimitGlobal(), c.global)
			testutil.Equal(t, "trusted hops", config.RateLimitTrustedHops(), c.hops)
		})
	}
}

// Only the worker count comes from the environment, and a malformed, zero or negative one keeps the default.
func TestLoadCleanupConfig(t *testing.T) {
	const customWorkers = 7
	cases := []struct {
		name    string
		value   string
		workers int
	}{
		{"default", constants.EmptyString, constants.DefaultCleanupWorkersPerType},
		{"chart value", strconv.Itoa(customWorkers), customWorkers},
		{"zero keeps the default", "0", constants.DefaultCleanupWorkersPerType},
		{"negative keeps the default", "-3", constants.DefaultCleanupWorkersPerType},
		{"garbage keeps the default", "abc", constants.DefaultCleanupWorkersPerType},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(constants.EnvCleanupWorkersPerType, c.value)
			testutil.Equal(t, "cleanup config", config.LoadCleanupConfig(), config.CleanupConfig{
				ReconcileTick:         5 * time.Second,
				ReconcilePassDeadline: 30 * time.Second,
				WorkersPerType:        c.workers,
				StreamMaxLen:          10000,
				SweeperInterval:       time.Minute,
				JobMaxAttempts:        5,
				DedupTTL:              10 * time.Minute,
				XClaimMinIdle:         time.Minute,
				ListTimeout:           10 * time.Second,
				PatchTimeout:          5 * time.Second,
				MaxConcurrentPatches:  4,
				BackoffInitial:        5 * time.Second,
				BackoffMax:            5 * time.Minute,
			})
		})
	}
}

// LoadConfig requires the WebAuthn relying-party env and wires it into the
// typed config; missing RP_* is a hard boot failure elsewhere.
func TestLoadConfig(t *testing.T) {
	t.Setenv("RP_ID", "localhost")
	t.Setenv("RP_NAME", "Dashboard App")
	t.Setenv("RP_ORIGIN", "http://localhost:3000")

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig = %v", err)
	}
	if cfg.WebAuthn.RPID != "localhost" || cfg.WebAuthn.RPName != "Dashboard App" {
		t.Fatalf("WebAuthn config not wired: %+v", cfg.WebAuthn)
	}
}

// Empty means 24 hours; anything but a whole number of hours, at least 1, refuses the bootstrap config and names the
// variable, and keeps the wait loaded before.
func TestAuthRequestWait(t *testing.T) {
	t.Setenv(constants.EnvBootstrapAdmin, "test@example.com")
	cases := []struct {
		value string
		want  time.Duration
		fails bool
	}{
		{constants.EmptyString, defaultWait, false},
		{sixHours, sixHourWait, false},
		{noHours, sixHourWait, true},
		{"-3", sixHourWait, true},
		{"a day", sixHourWait, true},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			t.Setenv(constants.EnvAuthRequestWaitHours, c.value)
			_, err := config.LoadBootstrapConfig()
			testutil.Equal(t, "refused", err != nil, c.fails)
			if c.fails {
				testutil.Equal(t, "names the variable", strings.Contains(err.Error(), constants.EnvAuthRequestWaitHours), true)
			}
			testutil.Equal(t, "wait", config.AuthRequestWait(), c.want)
		})
	}
}

// Neither flag has a default: an empty or unparsable value refuses to load, naming the variable.
func TestLoadCapabilities(t *testing.T) {
	const on, off = "true", "false"
	cases := []struct {
		rbac, plans string
		want        config.Capabilities
		failsOn     string
	}{
		{on, on, config.Capabilities{RBAC: true, ProtectionPlans: true}, constants.EmptyString},
		{off, on, config.Capabilities{ProtectionPlans: true}, constants.EmptyString},
		{on, off, config.Capabilities{RBAC: true}, constants.EmptyString},
		{off, off, config.Capabilities{}, constants.EmptyString},
		{constants.EmptyString, on, config.Capabilities{}, constants.EnvRBACEnabled},
		{"yes", on, config.Capabilities{}, constants.EnvRBACEnabled},
		{off, constants.EmptyString, config.Capabilities{}, constants.EnvProtectionPlansEnabled},
		{off, "yes", config.Capabilities{}, constants.EnvProtectionPlansEnabled},
	}
	for _, c := range cases {
		t.Run(c.rbac+"/"+c.plans, func(t *testing.T) {
			t.Setenv(constants.EnvRBACEnabled, c.rbac)
			t.Setenv(constants.EnvProtectionPlansEnabled, c.plans)
			err := config.LoadCapabilities()
			testutil.Equal(t, "refused", err != nil, c.failsOn != constants.EmptyString)
			if err != nil {
				testutil.Equal(t, "names the variable", strings.Contains(err.Error(), c.failsOn), true)
				return
			}
			testutil.Equal(t, "capabilities", config.GetCapabilities(), c.want)
		})
	}
}
