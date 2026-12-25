package constants

import (
	"time"

	"github.com/telark/telark/internal/api/errors"
)

const (
	ReleasesEnabledEnv              = "RELEASES_ENABLED"
	ReleasesRetentionDaysEnv        = "RELEASES_RETENTION_DAYS"
	ReleasesMaxDiskEnv              = "RELEASES_MAX_DISK_MI"
	ReleasesAuditIngestEnv          = "RELEASES_AUDIT_INGEST_ENABLED"
	ReleasesValueKeySecretEnv       = "RELEASES_VALUE_KEY_SECRET_NAME"
	ReleasesFingerprintKeySecretEnv = "RELEASES_FINGERPRINT_KEY_SECRET_NAME"
	TelarkVersionEnv                = "TELARK_VERSION"

	DefaultReleasesRetentionDays = 400
	MinReleasesRetentionDays     = 7
	MaxReleasesRetentionDays     = 36_500
	DefaultReleasesMaxDiskMi     = 256
	MinReleasesMaxDiskMi         = 64
	MaxReleasesMaxDiskMi         = 16 << 20
	ReleasesDay                  = 24 * time.Hour
	ReleasesMi                   = 1 << 20

	ReleasesDir             = "/ledger"
	ReleasesAuditTLSDir     = "/etc/telark/audit/tls"
	ReleasesWebhookTokenDir = "/etc/telark/audit/webhook"
	ReleasesImportTokenDir  = "/etc/telark/audit/import"
	ReleasesCertFile        = "tls.crt"
	ReleasesKeyFile         = "tls.key"
	ReleasesStopTimeout     = 20 * time.Second
	ReadinessReasonRelease  = "waiting for another exporter to let go of the release ledger"
)

const (
	ErrReleasesNumberInvalid errors.Error = "%s must be a whole number from %d to %d, not %q"
	ErrReleasesSigningKey    errors.Error = "releases are on, but %s is not set"
	ErrReleasesStopTimedOut  errors.Error = "the release feature did not stop in time, the next start recovers its ledger: %v"
)
