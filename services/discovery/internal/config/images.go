package config

import (
	"os"
	"strconv"
	"time"

	"github.com/telark/telark/services/discovery/internal/constants"
)

// ImagesInterval reads 0 as off and clamps any other value.
func ImagesInterval() (time.Duration, bool) {
	sec := envIntAllowZero(constants.EnvImagesIntervalSec, constants.DefaultImagesIntervalSec)
	if sec == constants.ImagesIntervalOff {
		return constants.ImagesIntervalOff, false
	}
	clamped := min(max(sec, constants.ImagesIntervalMinSec), constants.ImagesIntervalMaxSec)
	return time.Duration(clamped) * time.Second, clamped != sec
}

func ImagesRetention() (time.Duration, bool) {
	hours := envInt(constants.EnvImagesRetentionHours, constants.DefaultImagesRetentionHours)
	clamped := min(max(hours, constants.ImagesRetentionMinHours), constants.ImagesRetentionMaxHours)
	return time.Duration(clamped) * time.Hour, clamped != hours
}

// ScannerEnabled follows the chart's services.scanner.enabled.
func ScannerEnabled() bool {
	enabled, err := strconv.ParseBool(os.Getenv(constants.EnvScannerEnabled))
	return err == nil && enabled
}
