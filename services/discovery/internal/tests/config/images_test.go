package config

import (
	"fmt"
	"testing"
	"time"

	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const dayHours = 24

func TestImagesIntervalReadsZeroAsOffAndClamps(t *testing.T) {
	cases := []struct {
		raw     string
		want    time.Duration
		clamped bool
	}{
		{"", sec(constants.DefaultImagesIntervalSec), false},
		{"0", constants.ImagesIntervalOff, false},
		{"30", sec(constants.ImagesIntervalMinSec), true},
		{"7200", sec(constants.ImagesIntervalMaxSec), true},
		{"abc", sec(constants.DefaultImagesIntervalSec), false},
		{"-5", sec(constants.DefaultImagesIntervalSec), false},
		{"600", sec(midRangeCheckpointSec), false},
	}
	for _, tc := range cases {
		t.Setenv(constants.EnvImagesIntervalSec, tc.raw)
		got, clamped := config.ImagesInterval()
		testutil.Equal(t, fmt.Sprintf("interval for %q", tc.raw), got, tc.want)
		testutil.Equal(t, fmt.Sprintf("clamped for %q", tc.raw), clamped, tc.clamped)
	}
}

func TestImagesRetentionDefaultsAndClamps(t *testing.T) {
	cases := []struct {
		raw     string
		want    time.Duration
		clamped bool
	}{
		{"", constants.DefaultImagesRetentionHours * time.Hour, false},
		{"0", constants.DefaultImagesRetentionHours * time.Hour, false},
		{"9999", constants.ImagesRetentionMaxHours * time.Hour, true},
		{"abc", constants.DefaultImagesRetentionHours * time.Hour, false},
		{"24", dayHours * time.Hour, false},
	}
	for _, tc := range cases {
		t.Setenv(constants.EnvImagesRetentionHours, tc.raw)
		got, clamped := config.ImagesRetention()
		testutil.Equal(t, fmt.Sprintf("retention for %q", tc.raw), got, tc.want)
		testutil.Equal(t, fmt.Sprintf("clamped for %q", tc.raw), clamped, tc.clamped)
	}
}
