package config

import (
	"os"
	"time"

	"github.com/telark/telark/services/discovery/internal/constants"
)

func RegistryReaderAccount() string {
	return os.Getenv(constants.EnvRegistryReaderAccount)
}

func RegistryInterval() time.Duration {
	sec := envInt(constants.EnvRegistryIntervalSec, constants.DefaultRegistryIntervalSec)
	return time.Duration(min(max(sec, constants.RegistryIntervalMinSec), constants.RegistryIntervalMaxSec)) * time.Second
}

// Docker Hub counts each manifest read against a quota the nodes' own pulls share, so its images are read this far apart.
func RegistryDockerHubGap() time.Duration {
	sec := envIntAllowZero(constants.EnvRegistryDockerHubGapSec, constants.DefaultRegistryDockerHubGap)
	return time.Duration(min(sec, constants.RegistryDockerHubGapMaxSec)) * time.Second
}
