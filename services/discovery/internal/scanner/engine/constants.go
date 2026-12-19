package engine

// Trivy's command line, pinned with the binary in the Dockerfile: check each flag when the version changes.
const (
	commandImage       = "image"
	commandSBOM        = "sbom"
	flagCacheDir       = "--cache-dir"
	flagNoTelemetry    = "--disable-telemetry"
	flagNoVersionCheck = "--skip-version-check"
	flagNoProgress     = "--no-progress"
	flagConfig         = "--config="
	flagIgnoreFile     = "--ignorefile="
	flagMemoryCache    = "--cache-backend=memory"
	flagOffline        = "--offline-scan"
	flagSkipDB         = "--skip-db-update"
	flagSkipJavaDB     = "--skip-java-db-update"
	flagRemote         = "--image-src=remote"
	flagCycloneDX      = "--format=cyclonedx"
	flagJSON           = "--format=json"
	flagVulnOnly       = "--scanners=vuln"
	flagFindingsOnly   = "--list-all-pkgs=false"
	flagPlatform       = "--platform=linux/"
	flagMaxSize        = "--max-image-size=%dMB"
	flagTimeout        = "--timeout=%s"
	flagOutput         = "--output"
	flagDBOnly         = "--download-db-only"
	flagJavaDBOnly     = "--download-java-db-only"
	flagDBRepository   = "--db-repository="
	flagJavaRepository = "--java-db-repository="
	endOfFlags         = "--"

	envToken     = "TRIVY_REGISTRY_TOKEN="
	envHome      = "HOME="
	envTemp      = "TMPDIR="
	envMemory    = "GOMEMLIMIT=768MiB"
	envCertFile  = "SSL_CERT_FILE"
	envCertDir   = "SSL_CERT_DIR"
	envSeparator = "="

	digestSeparator = "@"
	dbMetadata      = "db/metadata.json"
	javaDBMetadata  = "java-db/metadata.json"
	tempPattern     = "run-"
	outputFile      = "out.json"
	osSeparator     = " "

	stderrTail     = 8 << 10
	logTail        = 300
	space          = ' '
	maxOutputBytes = 256 << 20
	waitDelay      = 5e9
	killedExitCode = -1
	classOS        = "os-pkgs"
	sourceNVD      = "nvd"
	schemeHTTPS    = "https://"
	dropRune       = -1
	none           = 0
	one            = 1
)
