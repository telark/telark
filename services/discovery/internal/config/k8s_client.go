package config

import (
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func ApplyKubernetesRESTRateLimit() {
	k8sclient.ApplyRESTClientRateLimitFromEnv(k8sclient.RateLimitEnv{
		QPSVar:       constants.EnvDiscoveryK8sClientQPS,
		BurstVar:     constants.EnvDiscoveryK8sClientBurst,
		DefaultQPS:   float64(constants.DefaultDiscoveryK8sClientQPS),
		DefaultBurst: constants.DefaultDiscoveryK8sClientBurst,
	})
}
