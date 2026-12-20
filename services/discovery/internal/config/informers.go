package config

import "github.com/telark/telark/services/discovery/internal/constants"

func InformerFlushRatePerSec() int {
	return envInt(constants.EnvDiscoveryInformerFlushRatePerSec, constants.DefaultInformerFlushRatePerSec)
}
