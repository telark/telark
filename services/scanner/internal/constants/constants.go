package constants

import "time"

const (
	LoggerPrefix     = "ScannerService: "
	ServiceID        = "scanner"
	EmptyString      = ""
	DefaultInitValue = 0
	DefaultAddValue  = 1
	ServerAddr       = ":8080"
	ReadTimeout      = 10 * time.Second
	ShutdownTimeout  = 10 * time.Second
	MaxBodyBytes     = 64 << 10

	ExitFailure = 1
	// Pinned in the Dockerfile: change both together.
	TrivyName = "trivy 0.76.2"
	TrivyPath = "/app/trivy"

	EnvDataDir         = "SCANNER_DATA_DIR"
	EnvDBRepository    = "SCANNER_DB_REPOSITORY"
	EnvJavaRepository  = "SCANNER_JAVA_DB_REPOSITORY"
	EnvImageTimeoutSec = "SCANNER_IMAGE_TIMEOUT_SEC"
	EnvMaxImageMB      = "SCANNER_MAX_IMAGE_MB"

	DefaultDataDir         = "/data"
	DefaultImageTimeoutSec = 900
	DefaultMaxImageMB      = 2048
)

// The worker: one image at a time, so the memory limit covers one Trivy process.
const (
	Consumer        = "scanner"
	JobBlock        = 5 * time.Second
	RefreshRetry    = 15 * time.Minute
	PullTokenWait   = 45 * time.Second
	MatchTimeout    = 5 * time.Minute
	DownloadTimeout = 30 * time.Minute
	SingleJob       = 1
	MaxAttempts     = 2
	MetaDBStateOK   = "ok"
	CompletePass    = "1"
	FieldDelimiter  = "\n"
	MaxFindingText  = 512 // bytes, as JSON
	JSONQuotes      = 2
	FirstPrintable  = ' '
	LastPrintable   = '~'
)

// The volume: one gzip file per version and kind, named after the digest's hex.
const (
	DirSBOM      = "sbom"
	DirReport    = "report"
	DirCache     = "cache"
	DirTemp      = "tmp"
	FileSuffix   = ".json.gz"
	PartSuffix   = ".part"
	AttemptFile  = "attempt.json"
	DirMode      = 0o700
	FileMode     = 0o600
	MaxSBOMBytes = 256 << 20

	ActionOpen    = "open"
	ActionPrepare = "prepare"
	ActionList    = "list"
	ActionRemove  = "remove"
	ActionWrite   = "write"
	ActionRead    = "read"
)

const (
	ParamDigest   = "digest"
	ParamOffset   = "offset"
	ParamLimit    = "limit"
	ParamSeverity = "severity"
	ParamA        = "a"
	ParamB        = "b"
)
