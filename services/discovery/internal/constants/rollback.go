package constants

import "time"

const (
	RollbackStatusPending    = "pending"
	RollbackStatusInProgress = "in_progress"
	RollbackStatusSuccess    = "success"
	RollbackStatusFailed     = "failed"
	RollbackStatusAborted    = "aborted"

	// Marker set while a rollback applies manifests, holding the rollback entry; the
	// informer flush folds the resulting changes and their pre-image into that entry.
	KeyPrefixRollbackApplying = "rollback:applying:"
	RollbackApplyingTTL       = 60 * time.Second
	// Serializes trigger/abort read-check-write across replicas.
	KeyPrefixLockRollback = "lock:rollback:"

	// Field manager recorded on the rollback Create/Update writes.
	RollbackFieldManager = "telark-discovery-service"

	// CRD schema keys.
	RollbackStatusKey     = "status"
	RollbackRollbacksKey  = "rollbacks"
	RollbackHistoryKey    = "history"
	RollbackChangeLogKey  = "changeLog"
	RollbackGenerationKey = "generation"

	// Workload kinds.
	RollbackKindDeployment     = "Deployment"
	RollbackKindServiceAccount = "ServiceAccount"
	RollbackKindSecret         = "Secret"
	RollbackKindConfigMap      = "ConfigMap"
	RollbackKindService        = "Service"
	RollbackKindNetworkPolicy  = "NetworkPolicy"
	RollbackKindStatefulSet    = "StatefulSet"
	RollbackKindDaemonSet      = "DaemonSet"
	RollbackKindJob            = "Job"
	RollbackKindCronJob        = "CronJob"

	// Controller timings.
	RollbackStaleInProgressAfter = 5 * time.Minute
	RollbackApplyTimeout         = 60 * time.Second
	// A long interval keeps the resync from stampeding K8s with one call per cached CR; watch
	// events still flow on actual changes regardless of it.
	RollbackInformerResyncSec   = 600
	DefaultRollbackWorkers      = 4
	EnvDiscoveryRollbackWorkers = "DISCOVERY_ROLLBACK_WORKERS"
	// The controller's own client budget, sized like the shared one: informer and prewarm
	// traffic must not queue a rollback's apply calls, nor the bucket slow a batch of rollbacks.
	RollbackK8sClientQPS         = 100
	RollbackK8sClientBurst       = 200
	RollbackProcessTimeout       = 3 * time.Minute
	RollbackSnapshotFetchTimeout = 30 * time.Second
	RollbackPatchTimeout         = 10 * time.Second
	RollbackRetryInterval        = 5 * time.Second
	RollbackRetryMaxAttempts     = 3
	// Bounds the detached context that records a failure: three patch attempts
	// plus the gaps between them, and nothing beyond that.
	RollbackFailureRecordTimeout = 45 * time.Second

	// Snapshot path parsing.
	RollbackSnapshotPathScopePrefix  = "/snapshots/"
	RollbackSnapshotPathDefaultScope = "apps"

	// Transient backpressure detection in reconcile errors.
	ClientRateLimiterWaitErrorSubstr = "client rate limiter Wait"

	// Rollback change log.
	RollbackFingerprintLen           = 8
	RollbackChangeClass              = "rollback"
	RollbackSeverityLow              = "low"
	RollbackChangeType               = "rollback"
	RollbackChangeField              = "snapshot"
	RollbackHistoryDescriptionFormat = "Rolled back to generation %d snapshot %s"
)
