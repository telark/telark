package config

import (
	"os"
	"strconv"
	"testing"

	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const flagOn, flagOff = "true", "false"

var featureFlags = []struct {
	env, name string
	read      func() (bool, error)
}{
	{constants.EnvProtectionPlansEnabled, "PROTECTION_PLANS_ENABLED", config.ProtectionPlansEnabled},
	{constants.EnvRBACEnabled, "RBAC_ENABLED", config.RBACEnabled},
}

func TestFeatureFlagsReadTrueOrFalse(t *testing.T) {
	for _, flag := range featureFlags {
		for raw, want := range map[string]bool{flagOn: true, flagOff: false} {
			t.Setenv(flag.env, raw)
			got, err := flag.read()
			if err != nil {
				t.Fatalf("%s=%q: %v", flag.name, raw, err)
			}
			testutil.Equal(t, flag.name+" for "+raw, got, want)
		}
	}
}

func TestFeatureFlagsRefuseEmptyOrGarbage(t *testing.T) {
	for _, flag := range featureFlags {
		for _, raw := range []string{"", "yes"} {
			t.Setenv(flag.env, raw)
			got, err := flag.read()
			if err == nil {
				t.Fatalf("%s=%q was accepted", flag.name, raw)
			}
			testutil.Equal(t, "error for "+raw, err.Error(),
				flag.name+" must be true or false: strconv.ParseBool: parsing "+strconv.Quote(raw)+": invalid syntax")
			testutil.Equal(t, flag.name+" for "+raw, got, false)
		}
	}
}

func TestFeatureFlagsRefuseAMissingVariable(t *testing.T) {
	for _, flag := range featureFlags {
		t.Setenv(flag.env, flagOn)
		if err := os.Unsetenv(flag.env); err != nil {
			t.Fatal(err)
		}
		if _, err := flag.read(); err == nil {
			t.Fatalf("a missing %s was accepted", flag.name)
		}
	}
}
