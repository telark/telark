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
	{constants.EnvReleasesEnabled, "RELEASES_ENABLED", config.ReleasesEnabled},
	{constants.EnvReleasesStoreValues, "RELEASES_STORE_FIELD_VALUES", config.ReleaseValuesStored},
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

func TestReleaseHiding(t *testing.T) {
	const names, patterns = "RELEASES_HIDDEN_NAMES", "RELEASES_HIDDEN_PATTERNS"
	for _, tc := range []struct{ names, patterns, want string }{
		{"", "", ""},
		{`["license"]`, `["^\\\u0024$"]`, ""},
		{`license`, "", names + " must be a JSON list of texts"},
		{`[]`, `{"a":1}`, patterns + " must be a JSON list of texts"},
		{`[]`, `["a","("]`, "features.releases.hiddenPatterns[1] must be a Go regular expression of 1 to 256 characters"},
	} {
		t.Setenv(names, tc.names)
		t.Setenv(patterns, tc.patterns)
		got, err := config.ReleaseHiding()
		if tc.want == "" {
			if err != nil || got == nil {
				t.Errorf("%s %s: got %v, %v", tc.names, tc.patterns, got, err)
			}
			continue
		}
		if got != nil || err == nil || err.Error() != tc.want {
			t.Errorf("%s %s: got %v, want %q", tc.names, tc.patterns, err, tc.want)
		}
	}
}
