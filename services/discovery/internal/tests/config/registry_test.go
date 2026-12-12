package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
)

const readerAccount = "telark-registry-reader-sa"

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRegistryReaderSettings(t *testing.T) {
	t.Setenv(constants.EnvRegistryReaderAccount, readerAccount)
	if got := config.RegistryReaderAccount(); got != readerAccount {
		t.Fatalf("account = %q", got)
	}
	cases := []struct {
		interval, gap         string
		wantInterval, wantGap time.Duration
	}{
		{"", "", sec(constants.DefaultRegistryIntervalSec), sec(constants.DefaultRegistryDockerHubGap)},
		{"1", "0", sec(constants.RegistryIntervalMinSec), sec(constants.DefaultInitValue)},
		{"99999", "999999", sec(constants.RegistryIntervalMaxSec), sec(constants.RegistryDockerHubGapMaxSec)},
	}
	for _, tc := range cases {
		t.Setenv(constants.EnvRegistryIntervalSec, tc.interval)
		t.Setenv(constants.EnvRegistryDockerHubGapSec, tc.gap)
		if got := config.RegistryInterval(); got != tc.wantInterval {
			t.Errorf("interval(%q) = %s, want %s", tc.interval, got, tc.wantInterval)
		}
		if got := config.RegistryDockerHubGap(); got != tc.wantGap {
			t.Errorf("gap(%q) = %s, want %s", tc.gap, got, tc.wantGap)
		}
	}
}

// exporter answers every config read with cfg, or fails the call when cfg is nil.
func exporter(t *testing.T, cfg *telarkconfig.TelarkConfig) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"status": http.StatusOK, "data": cfg})
	if err != nil {
		t.Fatal(err)
	}
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = roundTrip(func(*http.Request) (*http.Response, error) {
		if cfg == nil {
			return nil, errors.New("exporter away")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
}

func TestRegistrySecretReadsTheConfigOnEachCall(t *testing.T) {
	ref := &telarkconfig.SecretRef{Namespace: "team-a", Name: "regcred"}
	exporter(t, &telarkconfig.TelarkConfig{Images: &telarkconfig.ImagesConfig{RegistrySecret: ref}})
	got, err := tcfghelper.RegistrySecret(t.Context())
	if err != nil || got == nil || *got != *ref {
		t.Fatalf("secret = %+v, %v, want %+v", got, err, ref)
	}
	exporter(t, &telarkconfig.TelarkConfig{})
	if got, err := tcfghelper.RegistrySecret(t.Context()); err != nil || got != nil {
		t.Fatalf("without the images section = %+v, %v, want none", got, err)
	}
	exporter(t, nil)
	if _, err := tcfghelper.RegistrySecret(t.Context()); err == nil {
		t.Fatal("an unreadable config answered a reference")
	}
}
