package constants

import (
	"time"

	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
)

// Image usage: the leader samples PodMetrics into hourly and daily rollups; a sample interval of 0 turns it off.
const (
	EnvImagesUsageSampleSec      = "DISCOVERY_IMAGES_USAGE_SAMPLE_SEC"
	EnvImagesUsageHourlyDays     = "DISCOVERY_IMAGES_USAGE_HOURLY_DAYS"
	EnvImagesUsageDailyDays      = "DISCOVERY_IMAGES_USAGE_DAILY_DAYS"
	EnvImagesUsageMaxSeries      = "DISCOVERY_IMAGES_USAGE_MAX_SERIES"
	DefaultImagesUsageSampleSec  = 60
	DefaultImagesUsageHourlyDays = 14
	DefaultImagesUsageDailyDays  = 90
	DefaultImagesUsageMaxSeries  = 2000
	ImagesUsageOff               = 0
	ImagesUsageSampleMinSec      = 30
	ImagesUsageSampleMaxSec      = 600
	ImagesUsageHourlyMinDays     = 2
	// 21 days of hourly fields stay under Valkey's 512-entry listpack bound; past it a hash costs several times more.
	ImagesUsageHourlyMaxDays = 21
	ImagesUsageDailyMinDays  = 7
	ImagesUsageDailyMaxDays  = 365
	ImagesUsageSeriesMin     = 100
	ImagesUsageSeriesMax     = 20000
	// Weaker: a host that answers on a node's address then gets the kubelet reader's token.
	EnvKubeletInsecureTLS = "DISCOVERY_KUBELET_INSECURE_TLS"
	// The ServiceAccount whose short-lived tokens the kubelet reads send; empty turns them off.
	EnvKubeletReaderAccount = "DISCOVERY_KUBELET_READER_SA"
)

const (
	UsageIndexInterval   = 5 * time.Minute
	UsageWarmup          = 10 * time.Minute
	UsageSampleTimeout   = 45 * time.Second
	UsageFlushTimeout    = 10 * time.Second
	UsagePodPageSize     = 250
	UsageBatch           = 200
	UsageMaxPooled       = 20
	UsageHourlyTrim      = 24
	UsageDailyTrim       = 7
	UsageConfigMarkMask  = 0xFFFF
	UsageFlagHPA         = 1
	UsageFlagStalled     = 2
	UsageFlagHostNetwork = 4
	UsagePresentNet      = 1
	UsagePresentIO       = 2
	UsagePresentCFS      = 4
	UsagePresentStorage  = 8
	UsagePresentCache    = 16
	UsageKubeletParallel = 4
	// The kubelet reads of a tick end within this part of the interval, so unreachable nodes never delay the next tick.
	UsageKubeletShare    = 2
	UsageKubeletPort     = 10250
	UsageEventPageSize   = 500
	UsageMaxTimings      = 512
	UsageMaxPull         = time.Hour
	UsageMaxImageBytes   = 1 << 40
	UsageMedian          = 0.5
	UsageBasisPoints     = 10000
	UsageMillisPerSecond = 1000
	UsageMilliPerCore    = 1000.0
	UsageBytesPerMiB     = 1 << 20
	UsageBytesPerGiB     = 1 << 30
	UsageCPUStep         = 10
	UsageRequestHeadroom = 1.2
	UsageLimitHeadroom   = 1.5
	UsagePeakHeadroom    = 1.1
	UsageLeakFit         = 0.8
	UsageLeakGrowth      = 0.1
	UsageHealthHours     = 24
	UsageHealthMinHours  = 6
	UsageHealthFull      = 100
	// A new leader writes the scores again at its first full hour.
	UsageHealthTTL       = 2 * time.Hour
	UsagePercentile      = 0.95
	UsageMinBuckets      = 24 // The UI mirrors it as COMPARE_CONFIG.SIZING_MIN_HOURS.
	UsageMinChangePct    = 10.0
	UsageSpreadFactor    = 2.0
	UsageReplicaChange   = 0.2
	UsageMinEvents       = 3
	UsageEventRatio      = 2.0
	UsagePercent         = 100.0
	UsageRoundFactor     = 100.0
	UsageHalf            = 2
	UsageBytesPerKiB     = 1024
	HoursPerDay          = 24
	HoursPerWeek         = 168
	SecondsPerDay        = 86400
	UsageParamA          = "a"
	UsageParamB          = "b"
	UsageParamWorkload   = "workload"
	UsageScoreMin        = "-inf"
	UsageMetaLastSample  = "lastSampleAt"
	UsageMetaMetrics     = "metrics"
	UsageMetaKubelet     = "kubelet"
	UsageMetaCapped      = "capped"
	UsageMetaSeries      = "series"
	UsageTierNone        = 0
	UsageTierBeforeAfter = 1
	UsageTierSideBySide  = 2
	UsageTierCross       = 3
	UsageLevelNone       = 0
	UsageLevelLow        = 1
	UsageLevelMedium     = 2
	UsageLevelHigh       = 3
)

// The compare answer's vocabulary: the dashboard and the analyzer turn these codes into words.
const (
	UsageAlignedWeek         = "week"
	UsageAlignedDay          = "day"
	UsageAlignedHours        = "hours"
	UsageAlignedNone         = "none"
	UsageMetricMemory        = "memory"
	UsageMetricCPU           = "cpu"
	UsageMetricRestarts      = "restarts"
	UsageOutcomeHigher       = "higher"
	UsageOutcomeLower        = "lower"
	UsageOutcomeSame         = "same"
	UsageOutcomeInsufficient = "insufficient"
	UsageOutcomeNone         = "none"
	UsageConfidenceNone      = "none"
	UsageConfidenceLow       = "low"
	UsageConfidenceMedium    = "medium"
	UsageConfidenceHigh      = "high"
	UsageReasonNotEnough     = "not_enough_data"
	UsageReasonCross         = "cross_workload"
	UsageReasonSideBySide    = "side_by_side"
	UsageReasonResources     = "resources_changed"
	UsageReasonReplicas      = "replicas_changed"
	UsageReasonConfig        = "config_changed"
	UsageReasonHPA           = "hpa_active"
	UsageReasonMemoryLimit   = "memory_limit_differs"
	UsageReasonNoTraffic     = "no_traffic_signal"
	UsageReasonOOM           = "oom_kills"
)

// Health: what lowers a version's 0-100 score, and by how much. A regression seen in a comparison weighs by its
// confidence.
const (
	HealthOOMKills         = "oom_kills"
	HealthRestarts         = "restarts"
	HealthMemoryNearLimit  = "memory_near_limit"
	HealthMemoryGrowth     = "memory_growth"
	HealthCPUThrottled     = "cpu_throttled"
	HealthProbeFailures    = "probe_failures"
	HealthNetworkErrors    = "network_errors"
	HealthSlowStart        = "slow_start"
	HealthEphemeralGrowth  = "ephemeral_growth"
	HealthRolloutStalled   = "rollout_stalled"
	HealthOverProvisioned  = "over_provisioned"
	HealthMemoryRegression = "memory_regression"
	HealthRestartRegress   = "restart_regression"
	HealthCostOOM          = 20
	HealthCostHigh         = 15
	HealthCostStalled      = 10
	HealthCostMedium       = 10
	HealthCostLow          = 5
	HealthCostMinor        = 3
	HealthRestartsHigh     = 1.0
	HealthLimitHigh        = 0.9
	HealthLimitLow         = 0.8
	HealthThrottleHigh     = 0.25
	HealthThrottleLow      = 0.05
	HealthProbesHigh       = 1.0
	HealthNetworkErrorRate = 1.0
	HealthSlowReadySec     = 120.0
	HealthEphemeralMiBHour = 10.0
	HealthOverProvisionX   = 2.0
)

// Kubelet events the sampler reads at each index: image pulls and failed probes.
const (
	UsageEventPulled         = "Pulled"
	UsageEventUnhealthy      = "Unhealthy"
	UsageEventReason         = "reason="
	UsageEventKindPod        = "Pod"
	UsageEventContainerOpen  = "spec.containers{"
	UsageEventContainerClose = "}"
	// Go's regexp is linear. A message reads: Successfully pulled image "x" in 1.2s. Image size: 123 bytes.
	UsagePulledPattern    = `" in ([0-9][0-9.]*(?:ns|us|µs|ms|s|m|h)+)`
	UsageImageSizePattern = `Image size: ([0-9]+) bytes`
	UsageProgressDeadline = "ProgressDeadlineExceeded"
)

const (
	InfoImagesCompared           messages.Message = "image versions compared"
	InfoImagesBadCompare         messages.Message = "a must be a digest of the repository, and b another one when given"
	InfoImagesNoCompareWorkload  messages.Message = "workload does not run the versions asked for"
	InfImagesUsageOff            messages.Message = "[images] usage sampler off (DISCOVERY_IMAGES_USAGE_SAMPLE_SEC=0)"
	InfImagesUsageSettings       messages.Message = "[images] usage sampled every %s, hourly rollups kept %s, daily %s, at most %d series"
	WarnImagesUsageClamped       messages.Message = "[images] usage setting %s clamped to [%d, %d]"
	WarnImagesUsageNoMetrics     messages.Message = "[images] usage sampler not started, metrics client init failed: %v"
	WarnImagesUsageIndex         messages.Message = "[images] usage pod index not refreshed: %v"
	WarnImagesUsageMetrics       messages.Message = "[images] usage sample without metrics: %v"
	WarnImagesUsageWrite         messages.Message = "[images] usage rollups not written: %v"
	WarnImagesUsageSeriesIgnored messages.Message = "[images] usage series cap of %d reached, new series are not sampled"
	WarnImagesUsageKubelet       messages.Message = "[images] usage sample without the kubelet readings of %d of %d nodes: %v"
	WarnImagesUsageEvents        messages.Message = "[images] usage events not read: %v"
	WarnImagesUsageHealth        messages.Message = "[images] usage health scores not written: %v"
	WarnImagesKubeletClient      messages.Message = "[images] kubelet reads off, client init failed: %v"
	WarnImagesKubeletNoAccount   messages.Message = "[images] kubelet reads off: DISCOVERY_KUBELET_READER_SA is not set"
	WarnImagesKubeletInsecure    messages.Message = "[images] kubelet serving certificates are not verified (DISCOVERY_KUBELET_INSECURE_TLS=true)"
)

const (
	ErrImagesUsageStore   errors.Error = "image usage store: %w"
	ErrImagesUsageRead    errors.Error = "read image usage: %w"
	ErrImagesUsagePods    errors.Error = "list autoscalers: %w"
	ErrImagesUsageMetrics errors.Error = "list pod metrics: %w"
	ErrImagesUsageNoPair  errors.Error = "workload does not run the versions asked for"
	ErrImagesUsageEvents  errors.Error = "list %s events: %w"
	ErrImagesUsageDeploys errors.Error = "list deployments: %w"
)
