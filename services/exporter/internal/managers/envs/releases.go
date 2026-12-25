package envs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/runner"
	corev1 "k8s.io/client-go/kubernetes/typed/core/v1"
)

type ReleaseSettings struct {
	Enabled bool
	// Retention and MaxBytes are of the ledger with everything that counts toward it.
	Retention            time.Duration
	MaxBytes             int64
	AuditIngest          bool
	ValueKeySecret       string
	FingerprintKeySecret string
	SigningKey           string
	Version              string
}

// ReadReleases reads nothing but the switch while releases are off.
func ReadReleases() (ReleaseSettings, error) {
	on, err := featureFlag(constants.ReleasesEnabledEnv)
	if err != nil || !on {
		return ReleaseSettings{}, err
	}
	days, err := releaseNumber(constants.ReleasesRetentionDaysEnv, constants.DefaultReleasesRetentionDays,
		constants.MinReleasesRetentionDays, constants.MaxReleasesRetentionDays)
	if err != nil {
		return ReleaseSettings{}, err
	}
	disk, err := releaseNumber(constants.ReleasesMaxDiskEnv, constants.DefaultReleasesMaxDiskMi,
		constants.MinReleasesMaxDiskMi, constants.MaxReleasesMaxDiskMi)
	if err != nil {
		return ReleaseSettings{}, err
	}
	listens, err := featureFlag(constants.ReleasesAuditIngestEnv)
	if err != nil {
		return ReleaseSettings{}, err
	}
	// Without it anybody who reaches Valkey could write history.
	signingKey := os.Getenv(apiconstants.EnvEventsSigningKey)
	if signingKey == constants.EmptyString {
		return ReleaseSettings{}, fmt.Errorf(string(constants.ErrReleasesSigningKey), apiconstants.EnvEventsSigningKey)
	}
	return ReleaseSettings{
		Enabled: true, Retention: time.Duration(days) * constants.ReleasesDay, MaxBytes: int64(disk) * constants.ReleasesMi,
		AuditIngest: listens, SigningKey: signingKey, Version: strings.TrimSpace(getEnv(constants.TelarkVersionEnv)),
		ValueKeySecret:       strings.TrimSpace(getEnv(constants.ReleasesValueKeySecretEnv)),
		FingerprintKeySecret: strings.TrimSpace(getEnv(constants.ReleasesFingerprintKeySecretEnv)),
	}, nil
}

func (s *ReleaseSettings) Runner(secrets corev1.SecretInterface, valkey *redis.Client) runner.Config {
	cfg := runner.Config{
		Dir: constants.ReleasesDir, Retention: s.Retention, MaxBytes: s.MaxBytes, Valkey: valkey,
		Keys: keys.Config{
			Secrets: secrets, ValueSecret: s.ValueKeySecret, HashSecret: s.FingerprintKeySecret,
			ValueKeyDir: releases.ValueKeyDir, SigningKey: s.SigningKey, Version: s.Version,
		},
	}
	if s.AuditIngest {
		cfg.Audit = &audit.Config{
			Addr:             fmt.Sprintf(":%d", ingest.Port),
			CertFile:         filepath.Join(constants.ReleasesAuditTLSDir, constants.ReleasesCertFile),
			KeyFile:          filepath.Join(constants.ReleasesAuditTLSDir, constants.ReleasesKeyFile),
			WebhookTokenFile: filepath.Join(constants.ReleasesWebhookTokenDir, ingest.TokenKey),
			ImportTokenFile:  filepath.Join(constants.ReleasesImportTokenDir, ingest.TokenKey),
		}
	}
	return cfg
}

func releaseNumber(name string, fallback, lowest, highest int) (int, error) {
	text := strings.TrimSpace(getEnv(name))
	if text == constants.EmptyString {
		return fallback, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < lowest || n > highest {
		return constants.DefaultInitValue, fmt.Errorf(string(constants.ErrReleasesNumberInvalid), name, lowest, highest, text)
	}
	return n, nil
}
