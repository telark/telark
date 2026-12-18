package constants

import (
	"time"

	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
)

// The registry reader: its own pod and ServiceAccount, the one place that holds a registry credential.
const (
	EnvRegistryReaderAccount    = "DISCOVERY_REGISTRY_READER_SA"
	EnvRegistryIntervalSec      = "REGISTRY_READER_INTERVAL_SEC"
	EnvRegistryDockerHubGapSec  = "REGISTRY_READER_DOCKER_HUB_GAP_SEC"
	DefaultRegistryIntervalSec  = 30
	DefaultRegistryDockerHubGap = 600
	RegistryIntervalMinSec      = 10
	RegistryIntervalMaxSec      = 3600
	RegistryDockerHubGapMaxSec  = 86400
	RegistryImageTimeout        = 30 * time.Second
	RegistryRequestTimeout      = 10 * time.Second
	RegistryDialTimeout         = 5 * time.Second
	RegistrySecretTimeout       = 10 * time.Second
	RegistryIdleTimeout         = 30 * time.Second
	RegistryShutdownTimeout     = 5 * time.Second
	RegistryMaxIdleConns        = 4
	RegistryMaxManifestBytes    = 4 << 20
	RegistryMaxConfigBytes      = 4 << 20
	RegistryMaxTokenBytes       = 256 << 10
	RegistryMaxHeaderBytes      = 64 << 10
	RegistryMaxSecretBytes      = 1 << 20
	RegistryMaxRequests         = 12
	RegistryMaxChallengeParams  = 8
	RegistryHealthAddr          = ":8080"
	RegistryHealthLive          = "/api/v1/status/live"
	RegistryHealthReady         = "/api/v1/status/ready"
	RegistryStateOff            = "off"
	RegistryStatePending        = "pending"
	RegistryScheme              = "https"
	RegistryDockerHub           = "docker.io"
	RegistryDockerHubAPI        = "registry-1.docker.io"
	RegistryDockerHubIndex      = "index.docker.io"
	RegistryManifestURL         = "https://%s/v2/%s/manifests/%s"
	RegistryBlobURL             = "https://%s/v2/%s/blobs/%s"
	RegistryBaseURL             = "https://%s/v2/"
	RegistryPullInterval        = 5 * time.Second
	RegistryScope               = "repository:%s:pull"
	RegistryAccept              = "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, " +
		"application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json"
	RegistryHeaderAccept          = "Accept"
	RegistryHeaderAuthorization   = "Authorization"
	RegistryHeaderAuthenticate    = "Www-Authenticate"
	RegistryHeaderLocation        = "Location"
	RegistryBearer                = "Bearer"
	RegistryBasic                 = "Basic"
	RegistryParamRealm            = "realm"
	RegistryParamService          = "service"
	RegistryParamScope            = "scope"
	RegistryLabelSource           = "org.opencontainers.image.source"
	RegistryLabelRevision         = "org.opencontainers.image.revision"
	RegistryLabelAuthors          = "org.opencontainers.image.authors"
	RegistryOSLinux               = "linux"
	RegistryPlatformUnknown       = "unknown"
	RegistryCredentialSeparator   = ":"
	RegistryURLSchemeSeparator    = "://"
	RegistryPathSeparator         = "/"
	RegistryQuote                 = '"'
	RegistryComma                 = ','
	RegistryEquals                = "="
	RegistryPageDockerHubOfficial = "https://hub.docker.com/_/%s"
	RegistryPageDockerHub         = "https://hub.docker.com/r/%s"
	RegistryPageQuay              = "https://quay.io/repository/%s"
	RegistryPageDefault           = "https://%s"
	RegistryDockerLibrary         = "library/"
	RegistryQuay                  = "quay.io"
	RegistryRankAny               = 1
	RegistryRankLinux             = 2
	RegistryRankOwn               = 3
	ImagesApplicationMax          = 253
	RuneDropped                   = -1
)

const (
	InfoImagesApplicationRead messages.Message = "application images read"
	InfoImagesNoApplication   messages.Message = "application not found"
	InfoImagesBadApplication  messages.Message = "name must be an application name of at most 253 characters"
	InfoRegistryWork          messages.Message = "registry work listed"
	InfoRegistryPulls         messages.Message = "registry pulls checked"
	InfoRegistryReported      messages.Message = "registry report stored"
	InfoRegistryAccessRead    messages.Message = "registry access read"
	InfoRegistryBadReport     messages.Message = "registry report refused: %s"
	InfRegistryReaderStart    messages.Message = "[registry] reader every %s, Docker Hub one image per %s"
	InfRegistryAccess         messages.Message = "[registry] secret %q/%q: access %s"
	WarnRegistryWork          messages.Message = "[registry] work unreadable: %v"
	WarnRegistryReport        messages.Message = "[registry] report not stored: %v"
	WarnRegistryKubeClient    messages.Message = "[registry] kube client init failed: %v"
	WarnRegistryHealthServer  messages.Message = "[registry] health listener stopped: %v"
	WarnRegistryPulls         messages.Message = "[registry] scanner pull tokens: %v"
	WarnRegistryPullsCheck    messages.Message = "[registry] scanner pulls not checked, none answered: %v"
	WarnRegistryApplications  messages.Message = "[images] applications unreadable, the list keeps its last ones: %v"
	WarnImagesUsageUnread     messages.Message = "[images] metrics-server unreadable, the versions carry no live usage: %v"
)

const (
	ErrRegistryReportSize        errors.Error = "more than %d results"
	ErrRegistryReportImage       errors.Error = "result %d names no repository and sha256 digest"
	ErrRegistryReportState       errors.Error = "result %d has an unknown state"
	ErrRegistryReportUnissued    errors.Error = "result %d answers no version of the last work list"
	ErrRegistryReportAccess      errors.Error = "unknown access state"
	ErrRegistrySecretUnavailable errors.Error = "registry secret reference unavailable: %v"
	ErrRegistryRefused           errors.Error = "refused"
	ErrRegistryOversize          errors.Error = "answer too large"
	ErrRegistryUnsafeAddress     errors.Error = "%w: address %s is loopback, link-local, multicast or unspecified"
	ErrRegistryNotHTTPS          errors.Error = "%w: a registry url that is not https"
	ErrRegistryRealm             errors.Error = "%w: token realm outside the registry's domain"
	ErrRegistryDigest            errors.Error = "%w: answer does not match its digest"
	ErrRegistryContent           errors.Error = "%w: answer names no usable image"
	ErrRegistryRequests          errors.Error = "%w: more than %d requests for one image"
	ErrRegistryAuthentication    errors.Error = "registry refused the request"
	ErrRegistryMissing           errors.Error = "registry does not hold it"
	ErrRegistryUnavailable       errors.Error = "registry unavailable"
	ErrRegistryRequest           errors.Error = "registry request: %w"
)
