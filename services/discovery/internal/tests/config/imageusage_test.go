package config

import (
	"fmt"
	"testing"
	"time"

	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const tooLow = "1"

func days(n int) time.Duration {
	return time.Duration(n) * dayHours * time.Hour
}

func TestImagesUsageSampleReadsZeroAsOffAndClamps(t *testing.T) {
	cases := []struct {
		raw     string
		want    time.Duration
		clamped bool
	}{
		{"", sec(constants.DefaultImagesUsageSampleSec), false},
		{"0", constants.ImagesUsageOff, false},
		{"5", sec(constants.ImagesUsageSampleMinSec), true},
		{"7200", sec(constants.ImagesUsageSampleMaxSec), true},
		{"abc", sec(constants.DefaultImagesUsageSampleSec), false},
	}
	for _, tc := range cases {
		t.Setenv(constants.EnvImagesUsageSampleSec, tc.raw)
		got, clamped := config.ImagesUsageSample()
		testutil.Equal(t, fmt.Sprintf("sample for %q", tc.raw), got, tc.want)
		testutil.Equal(t, fmt.Sprintf("clamped for %q", tc.raw), clamped, tc.clamped)
	}
}

func TestImagesUsageRetentionsAndCapDefaultAndClamp(t *testing.T) {
	cases := []struct {
		env, raw string
		read     func() (any, bool)
		want     any
		clamped  bool
	}{
		{constants.EnvImagesUsageHourlyDays, "", hourlyDays, days(constants.DefaultImagesUsageHourlyDays), false},
		{constants.EnvImagesUsageHourlyDays, tooLow, hourlyDays, days(constants.ImagesUsageHourlyMinDays), true},
		{constants.EnvImagesUsageHourlyDays, "60", hourlyDays, days(constants.ImagesUsageHourlyMaxDays), true},
		{constants.EnvImagesUsageDailyDays, "", dailyDays, days(constants.DefaultImagesUsageDailyDays), false},
		{constants.EnvImagesUsageDailyDays, tooLow, dailyDays, days(constants.ImagesUsageDailyMinDays), true},
		{constants.EnvImagesUsageDailyDays, "999", dailyDays, days(constants.ImagesUsageDailyMaxDays), true},
		{constants.EnvImagesUsageMaxSeries, "", maxSeries, constants.DefaultImagesUsageMaxSeries, false},
		{constants.EnvImagesUsageMaxSeries, tooLow, maxSeries, constants.ImagesUsageSeriesMin, true},
		{constants.EnvImagesUsageMaxSeries, "999999", maxSeries, constants.ImagesUsageSeriesMax, true},
	}
	for _, tc := range cases {
		t.Setenv(tc.env, tc.raw)
		got, clamped := tc.read()
		testutil.Equal(t, fmt.Sprintf("%s=%q", tc.env, tc.raw), got, tc.want)
		testutil.Equal(t, fmt.Sprintf("%s=%q clamped", tc.env, tc.raw), clamped, tc.clamped)
	}
}

func hourlyDays() (any, bool) { return config.ImagesUsageHourly() }

func dailyDays() (any, bool) { return config.ImagesUsageDaily() }

func maxSeries() (any, bool) { return config.ImagesUsageMaxSeries() }

func TestKubeletInsecureTLSIsOffUnlessTrue(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{{"", false}, {"false", false}, {"yes", false}, {"true", true}, {" TRUE\n", true}}
	for _, tc := range cases {
		t.Setenv(constants.EnvKubeletInsecureTLS, tc.raw)
		testutil.Equal(t, fmt.Sprintf("%s=%q", constants.EnvKubeletInsecureTLS, tc.raw), config.KubeletInsecureTLS(), tc.want)
	}
}

func TestKubeletReaderAccountIsReadAsSet(t *testing.T) {
	for _, raw := range []string{"", "telark-kubelet-reader-sa"} {
		t.Setenv(constants.EnvKubeletReaderAccount, raw)
		testutil.Equal(t, constants.EnvKubeletReaderAccount, config.KubeletReaderAccount(), raw)
	}
}
