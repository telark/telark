package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/services/discovery/internal/constants"
)

// ImagesUsageSample reads 0 as off and clamps any other value.
func ImagesUsageSample() (time.Duration, bool) {
	sec := envIntAllowZero(constants.EnvImagesUsageSampleSec, constants.DefaultImagesUsageSampleSec)
	if sec == constants.ImagesUsageOff {
		return constants.ImagesUsageOff, false
	}
	clamped := min(max(sec, constants.ImagesUsageSampleMinSec), constants.ImagesUsageSampleMaxSec)
	return time.Duration(clamped) * time.Second, clamped != sec
}

func ImagesUsageHourly() (time.Duration, bool) {
	days := envInt(constants.EnvImagesUsageHourlyDays, constants.DefaultImagesUsageHourlyDays)
	clamped := min(max(days, constants.ImagesUsageHourlyMinDays), constants.ImagesUsageHourlyMaxDays)
	return time.Duration(clamped) * constants.HoursPerDay * time.Hour, clamped != days
}

func ImagesUsageDaily() (time.Duration, bool) {
	days := envInt(constants.EnvImagesUsageDailyDays, constants.DefaultImagesUsageDailyDays)
	clamped := min(max(days, constants.ImagesUsageDailyMinDays), constants.ImagesUsageDailyMaxDays)
	return time.Duration(clamped) * constants.HoursPerDay * time.Hour, clamped != days
}

func ImagesUsageMaxSeries() (int, bool) {
	series := envInt(constants.EnvImagesUsageMaxSeries, constants.DefaultImagesUsageMaxSeries)
	clamped := min(max(series, constants.ImagesUsageSeriesMin), constants.ImagesUsageSeriesMax)
	return clamped, clamped != series
}

// KubeletInsecureTLS is off unless set to true: anything else keeps each kubelet's serving certificate verified.
func KubeletInsecureTLS() bool {
	insecure, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(constants.EnvKubeletInsecureTLS)))
	return err == nil && insecure
}

func KubeletReaderAccount() string {
	return os.Getenv(constants.EnvKubeletReaderAccount)
}
