package config

import "github.com/telark/telark/services/discovery/internal/constants"

func RollbackWorkers() int {
	return envInt(constants.EnvDiscoveryRollbackWorkers, constants.DefaultRollbackWorkers)
}

func InformerFlushRatePerSec() int {
	return envInt(constants.EnvDiscoveryInformerFlushRatePerSec, constants.DefaultInformerFlushRatePerSec)
}
