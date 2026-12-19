package images

import "time"

// Discovery owns and writes every key; the analyzer reads images:wc, images:meta and images:moved (its constants mirror these).
const (
	WorkloadKeyPrefix   = "images:wc:"
	RepositoryKeyPrefix = "images:repo:"
	HistoryKeyPrefix    = "images:hist:"
	SummaryKey          = "images:sum"
	MovedKey            = "images:moved"
	MetaKey             = "images:meta"
	MemberSeparator     = "/"
	ContainerPrefix     = "c/"
	InitContainerPrefix = "i/"
	MetaLastPassAt      = "lastPassAt"
	MetaComplete        = "complete"
	MetaExcluded        = "excluded"
)

// Hard bounds: Valkey never evicts, so past a cap the entries with the fewest pods are dropped and the pass is marked truncated.
const (
	MaxRepositories            = 1000
	MaxVersionsPerRepository   = 32
	MaxTagsPerVersion          = 8
	MaxWorkloadRefsPerVersion  = 20
	MaxNamespacesPerRepository = 20
	MaxWorkloadContainers      = 20000
	MaxContainersPerWorkload   = 32
	MaxDigestsPerContainer     = 4
	MaxHistoryEvents           = 50
	MaxMovedEntries            = 10000
	MaxValueBytes              = 8 << 10
	MaxPassBytes               = 16 << 20
	HistoryTTL                 = 30 * 24 * time.Hour
	MovedWindow                = 24 * time.Hour
)

// Registry metadata: discovery stores what the registry reader reports, one field per repository and digest.
const (
	RegistryKey                = "images:reg"
	RegistryAccessKey          = "images:regaccess"
	RegistryIssuedKey          = "images:regissued"
	RegistryFieldSeparator     = "@"
	DigestPrefix               = "sha256:"
	DigestHexLength            = 64
	hexDigits                  = "0123456789abcdef"
	RegistryOK                 = "ok"
	RegistryAuth               = "authentication"
	RegistryMissing            = "not_found"
	RegistryUnreachable        = "unreachable"
	RegistryTooLarge           = "too_large"
	RegistryInvalid            = "invalid"
	AccessUnset                = "unset"
	AccessGranted              = "granted"
	AccessNotGranted           = "not_granted"
	AccessNotFound             = "not_found"
	AccessInvalid              = "invalid"
	AccessError                = "error"
	MaxRegistryBatch           = 50
	MaxRegistryText            = 512
	MaxRegistryPlatform        = 32
	MaxApplicationsPerRepo     = 20
	MaxPullSecretsPerWorkload  = 8
	MaxWorkloadsPerApplication = 200
	RegistryRetryAfter         = time.Hour
	RegistryAccessTTL          = 5 * time.Minute
	// A reader's cycle reports within this of reading its work list, which is the only list a report may answer.
	RegistryIssuedTTL = time.Hour
)

// Usage rollups: discovery's sampler owns and writes every key; the analyzer reads images:ru:h, images:ru:meta and
// images:cmp (its constants mirror these).
const (
	UsageHourlyKeyPrefix     = "images:ru:h:"
	UsageDailyKeyPrefix      = "images:ru:d:"
	UsageRepositoryKeyPrefix = "images:ru:repo:"
	UsageIndexKey            = "images:ru:idx"
	UsageMetaKey             = "images:ru:meta"
	ComparisonKeyPrefix      = "images:cmp:"
	SeriesSeparator          = "|"
	// What the kubelets report (network, storage, throttling) and pod events add, beside each hourly bucket.
	UsageExtraKeyPrefix = "images:ru:x:"
	// One field per repository@digest and one per repository (its lowest version): the 0-100 health score.
	UsageHealthKey = "images:ru:health"
)

// Vulnerability scans. Discovery adds jobs to ScanStream and writes ScanSettingsKey; the scanner consumes the stream and
// owns ScanSummaryKey (a hash, one field per digest) and ScanMetaKey. A version without a field is still pending.
const (
	ScanStream          = "images:scan"
	ScanGroup           = "scanner"
	ScanSummaryKey      = "images:vuln"
	ScanMetaKey         = "images:scanmeta"
	ScanSettingsKey     = "images:scanconf"
	ScanFieldRepository = "repository"
	RepositoryParam     = "repository"
	ScanFieldDigest     = "digest"
	MaxScanQueue        = 5000

	ScanPending     = "pending"
	ScanScanned     = "scanned"
	ScanFailed      = "failed"
	ScanUnsupported = "unsupported"
	// Discovery's own answer for a version it never queues, since skipRegistries names its registry.
	ScanSkipped = "skipped"

	// Why a scan failed, beside RegistryAuth, RegistryMissing, RegistryUnreachable and RegistryTooLarge.
	ScanTimeout    = "timeout"
	ScanPlatform   = "platform"
	ScanNoDatabase = "database"
	ScanError      = "error"

	SeverityCritical = "CRITICAL"
	SeverityHigh     = "HIGH"
	SeverityMedium   = "MEDIUM"
	SeverityLow      = "LOW"
	SeverityUnknown  = "UNKNOWN"

	rankUnknown  = 0
	rankLow      = 1
	rankMedium   = 2
	rankHigh     = 3
	rankCritical = 4

	DefaultScanPage      = 100
	MaxScanPage          = 500
	MaxScanDiffItems     = 500
	DefaultRescanHours   = 24
	MaxRescanHours       = 168
	MaxPullTokenBytes    = 16 << 10
	ScanSignatureHeader  = "X-Scanner-Signature"
	EnvScannerSigningKey = "TELARK_SCANNER_SIGNING_KEY"
)
