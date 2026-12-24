package settings

import (
	"testing"
	"time"

	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

const (
	signingKey = "events-key"
	retention  = "RELEASES_RETENTION_DAYS"
	disk       = "RELEASES_MAX_DISK_MI"

	shortest = 7 * 24 * time.Hour
	usual    = 400 * 24 * time.Hour
	smallest = 64 << 20
	roomy    = 256 << 20
)

func set(t *testing.T, changes map[string]string) {
	t.Helper()
	all := map[string]string{
		"RELEASES_ENABLED": "true", retention: "400", disk: "256", "RELEASES_AUDIT_INGEST_ENABLED": "false",
		"RELEASES_VALUE_KEY_SECRET_NAME": "value", "RELEASES_FINGERPRINT_KEY_SECRET_NAME": "", "TELARK_EVENTS_SIGNING_KEY": signingKey,
		"TELARK_VERSION": "0.4.0-dev",
	}
	for name, value := range changes {
		all[name] = value
	}
	for name, value := range all {
		t.Setenv(name, value)
	}
}

func TestOffReadsNothingElse(t *testing.T) {
	set(t, map[string]string{"RELEASES_ENABLED": "false", retention: "wrong", "RELEASES_AUDIT_INGEST_ENABLED": ""})
	if got, err := envmanager.ReadReleases(); err != nil || got != (envmanager.ReleaseSettings{}) {
		t.Errorf("settings = %+v, %v", got, err)
	}
}

func TestSettingsReachTheRunner(t *testing.T) {
	set(t, map[string]string{retention: "7", disk: "64", "RELEASES_AUDIT_INGEST_ENABLED": "true"})
	got, err := envmanager.ReadReleases()
	if err != nil {
		t.Fatal(err)
	}
	cfg := got.Runner(nil, nil)
	if cfg.Dir != "/ledger" || cfg.Retention != shortest || cfg.MaxBytes != smallest {
		t.Errorf("ledger = %s, %s, %d", cfg.Dir, cfg.Retention, cfg.MaxBytes)
	}
	keysWant := keys.Config{ValueSecret: "value", SigningKey: signingKey, Version: "0.4.0-dev", ValueKeyDir: "/etc/telark/release-keys/value"}
	if cfg.Keys != keysWant {
		t.Errorf("keys = %+v", cfg.Keys)
	}
	want := audit.Config{
		Addr: ":8444", CertFile: "/etc/telark/audit/tls/tls.crt", KeyFile: "/etc/telark/audit/tls/tls.key",
		WebhookTokenFile: "/etc/telark/audit/webhook/token", ImportTokenFile: "/etc/telark/audit/import/token",
	}
	if cfg.Audit == nil || *cfg.Audit != want {
		t.Errorf("audit = %+v", cfg.Audit)
	}
}

func TestEmptyNumbersTakeTheDefaults(t *testing.T) {
	set(t, map[string]string{retention: "", disk: " "})
	got, err := envmanager.ReadReleases()
	if err != nil {
		t.Fatal(err)
	}
	if cfg := got.Runner(nil, nil); cfg.Retention != usual || cfg.MaxBytes != roomy || cfg.Audit != nil {
		t.Errorf("config = %s, %d, %v", cfg.Retention, cfg.MaxBytes, cfg.Audit)
	}
}

func TestABadSettingStopsTheStart(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"RELEASES_ENABLED", "", `RELEASES_ENABLED must be true or false, not ""`},
		{retention, "6", `RELEASES_RETENTION_DAYS must be a whole number from 7 to 36500, not "6"`},
		{retention, "a year", `RELEASES_RETENTION_DAYS must be a whole number from 7 to 36500, not "a year"`},
		{disk, "63", `RELEASES_MAX_DISK_MI must be a whole number from 64 to 16777216, not "63"`},
		{disk, "16777217", `RELEASES_MAX_DISK_MI must be a whole number from 64 to 16777216, not "16777217"`},
		{"RELEASES_AUDIT_INGEST_ENABLED", "yes", `RELEASES_AUDIT_INGEST_ENABLED must be true or false, not "yes"`},
		{"TELARK_EVENTS_SIGNING_KEY", "", "releases are on, but TELARK_EVENTS_SIGNING_KEY is not set"},
	} {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			set(t, map[string]string{tc.name: tc.value})
			if _, err := envmanager.ReadReleases(); err == nil || err.Error() != tc.want {
				t.Errorf("error = %v, want %s", err, tc.want)
			}
		})
	}
}
