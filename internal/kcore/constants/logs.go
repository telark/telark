package constants

import (
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
)

const (
	ErrFailedToInitializeMetricsClient errors.Error     = "failed to initialize metrics client: %v"
	ErrFailedToCreateMetricsClient     errors.Error     = "failed to create metrics client: %v"
	ErrMetricsInClusterConfig          errors.Error     = "failed to create Kubernetes in-cluster config: %w"
	ErrNoPodsFoundMatchingSelectors    errors.Error     = "no pods found matching selectors"
	ErrMetricsAdapterOrClientNil       errors.Error     = "metricsAdapter or its Client is nil"
	InfoMetricsAPICircuitBreakerOpen   messages.Message = "metrics API circuit breaker is open"
	InfoMetricsAPIUnavailable          messages.Message = "metrics API not available, using empty " +
		"defaults"
	InfoFailedToListPodMetrics messages.Message = "failed to list pod metrics: %v"

	ErrFailedToFetchDeployments     errors.Error = "failed to fetch deployments from namespace %s: %v"
	ErrFailedToFetchStatefulsets    errors.Error = "failed to fetch statefulsets from namespace %s: %v"
	ErrFailedToFetchDaemonsets      errors.Error = "failed to fetch daemonsets from namespace %s: %v"
	ErrFailedToFetchJobs            errors.Error = "failed to fetch jobs from namespace %s: %v"
	ErrFailedToFetchNamespaces      errors.Error = "failed to fetch namespaces: %v"
	ErrFailedToFetchServices        errors.Error = "failed to fetch services from namespace %s: %v"
	ErrFailedToFetchConfigMaps      errors.Error = "failed to fetch configmaps from namespace %s: %v"
	ErrFailedToFetchSecrets         errors.Error = "failed to fetch secrets from namespace %s: %v"
	ErrFailedToFetchIngresses       errors.Error = "failed to fetch ingresses from namespace %s: %v"
	ErrFailedToFetchNetworkPolicies errors.Error = "failed to fetch networkpolicies from namespace %s: %v"
	ErrFailedToFetchPVCs            errors.Error = "failed to fetch persistentvolumeclaims from namespace %s: %v"
	ErrFailedToGetPVC               errors.Error = "failed to get persistentvolumeclaim %s from namespace %s: %v"
	ErrPVCStorageCapacityMissing    errors.Error = "persistentvolumeclaim %s in namespace %s has no storage capacity"
	ErrFailedToFetchHPAs            errors.Error = "failed to fetch horizontalpodautoscalers from namespace %s: %v"
	ErrFailedToFetchVPAs            errors.Error = "failed to fetch verticalpodautoscalers from namespace %s: %v"
	ErrFailedToFetchServiceAccounts errors.Error = "failed to fetch serviceaccounts from namespace %s: %v"
	ErrWorkloadPodSelector          errors.Error = "pod selector of %s %s/%s: %w"
	ErrWorkloadPodSelectorEmpty     errors.Error = "%s %s/%s has no pod selector"
	ErrUnsupportedWorkloadKind      errors.Error = "unsupported workload kind %q"
	ErrFailedToListWorkloadPods     errors.Error = "failed to list pods of %s %s/%s: %w"
	ErrFailedToGetServerVersion     errors.Error = "failed to get server version: %v"

	ErrInvalidMetadata errors.Error = "invalid metadata: %v"

	LoggerPrefixK8sMetrics                 = "KubernetesMetrics: "
	LoggerPrefixK8sManager                 = "KubernetesManager: "
	LoggerPrefixWorkloadUsage              = "WorkloadUsage: "
	ErrTimeout                errors.Error = "operation timed out"
)
