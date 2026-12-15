package config

import (
	"cmp"
	"os"
	"strconv"
	"time"

	"github.com/telark/telark/services/scanner/internal/constants"
)

func DataDir() string {
	return cmp.Or(os.Getenv(constants.EnvDataDir), constants.DefaultDataDir)
}

// Empty keeps Trivy's public repositories.
func DBRepository() string {
	return os.Getenv(constants.EnvDBRepository)
}

func JavaDBRepository() string {
	return os.Getenv(constants.EnvJavaRepository)
}

func ImageTimeout() time.Duration {
	return time.Duration(positive(constants.EnvImageTimeoutSec, constants.DefaultImageTimeoutSec)) * time.Second
}

func MaxImageMB() int {
	return positive(constants.EnvMaxImageMB, constants.DefaultMaxImageMB)
}

func positive(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= constants.DefaultInitValue {
		return fallback
	}
	return value
}
