package config

import (
	"fmt"
	"testing"

	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const overrideRollbackWorkers = 8

// Anything unparsable or non-positive falls back to the default worker count.
func TestRollbackWorkers(t *testing.T) {
	cases := map[string]int{
		"":    constants.DefaultRollbackWorkers,
		"8":   overrideRollbackWorkers,
		"0":   constants.DefaultRollbackWorkers,
		"-3":  constants.DefaultRollbackWorkers,
		"abc": constants.DefaultRollbackWorkers,
	}
	for raw, want := range cases {
		t.Setenv(constants.EnvDiscoveryRollbackWorkers, raw)
		testutil.Equal(t, fmt.Sprintf("workers for %q", raw), config.RollbackWorkers(), want)
	}
}
