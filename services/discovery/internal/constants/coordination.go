package constants

import "time"

const (
	StreamOperations                      = "streams:discovery:operations"
	ConsumerGroupName                     = "telark-discovery-consumer-group"
	StreamMsgFieldAppName                 = "appName"
	StreamMsgFieldNamespace               = "namespace"
	StreamMsgFieldCycleID                 = "cycleID"
	StreamMsgFieldOperation               = "operation"
	StreamMsgFieldEnqueuedAt              = "enqueuedAt"
	StreamMsgFieldAttempts                = "attempts"
	KeyPrefixLockApp                      = "lock:app:"
	KeyPrefixAnalyzerInflight             = "analyzer:inflight:"
	KeyAnalyzerReview                     = "analyzer:review"
	KeyPrefixLockGen                      = "lock:gen:"
	KeyPrefixOpState                      = "ops:"
	KeyPrefixDedup                        = "dedup:"
	KeyPrefixGraceScale                   = "grace:scale:"
	KeyPrefixReplicaHB                    = "replica:"
	KeyPrefixResetCooldown                = "reset:cooldown:"
	KeySuffixReplicaHB                    = ":heartbeat"
	KeySuffixReplicaAddr                  = ":addr"
	KeyElectionPrewarm                    = "election:prewarm"
	OperationTypePrewarm                  = "prewarm"
	StepEnqueued                          = "enqueued"
	StepAcquiringLock                     = "acquiring_lock"
	StepProcessing                        = "processing"
	StepCompleted                         = "completed"
	StepFailed                            = "failed"
	EnvReplicaID                          = "HOSTNAME"
	EnvPodIP                              = "POD_IP"
	LabelComponent                        = "app.kubernetes.io/component"
	CoordinationBatchSize                 = 10
	CoordinationBatchBlock                = 2 * time.Second
	CoordinationMaxRetryAttempts          = 5
	CoordinationLockTTL                   = 120 * time.Second
	CoordinationLockHeartbeat             = 30 * time.Second
	CoordinationElectionTTL               = 15 * time.Second
	CoordinationElectionRenew             = 5 * time.Second
	CoordinationDedupTTL                  = 60 * time.Second
	CoordinationStaleClaimMinIdle         = 300 * time.Second
	CoordinationStaleClaimInterval        = 60 * time.Second
	CoordinationShutdownCleanupTimeoutSec = 45
	CoordinationElectionResignTimeoutSec  = 5
	CoordinationBackgroundProcessingSlots = 4
	DiscoveryLeaderGatePoll               = 500 * time.Millisecond
	// The leader's rediscovery cycle: without it, namespaces and workloads created after
	// startup are only picked up by a restart or a leadership change.
	PrewarmInterval           = 60 * time.Second
	PrewarmCycleTTL           = 24 * time.Hour
	GraceScaleTTL             = 90 * time.Second
	ResetCooldownTTL          = 60 * time.Second
	ResetLoopGuardLogAt int64 = 3
	// Bounds the operations stream in Redis; entries older than the cap are
	// long acked and only cost memory (it reached 17k entries unbounded).
	OperationsStreamMaxLen int64 = 20000
	// In-flight jobs of the running workers do not count as a backlog.
	PrewarmBacklogTolerance int64 = 8
)

// Leader rediscovery cycle bookkeeping the UI reads (see coordination.CycleStatus).
const (
	KeyPrewarmCycle             = "prewarm:cycle"
	PrewarmCycleFieldStartedAt  = "startedAt"
	PrewarmCycleFieldFinishedAt = "finishedAt"
	PrewarmCycleFieldEnqueued   = "enqueued"
)

const (
	StreamNoGroupError = "NOGROUP"
	// XREADGROUP without BLOCK: an idle reader holds no pooled connection.
	StreamNoBlock = -1
)
