package config

import (
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

func TestScannerEnabledOnlyWhenTrue(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "false": false, "on": false, "true": true} {
		t.Setenv(constants.EnvScannerEnabled, raw)
		testutil.Equal(t, "scanner enabled for "+raw, config.ScannerEnabled(), want)
	}
}

func TestImagesScanningReadsTheConfigOrTheDefaults(t *testing.T) {
	defaults := telarkconfig.ScanningConfig{Enabled: true, RescanIntervalHours: imagedata.DefaultRescanHours}
	paused := telarkconfig.ScanningConfig{RescanIntervalHours: dayHours}
	cases := map[string]struct {
		images *telarkconfig.ImagesConfig
		want   telarkconfig.ScanningConfig
	}{
		"no images section":   {nil, defaults},
		"no scanning section": {&telarkconfig.ImagesConfig{}, defaults},
		"paused":              {&telarkconfig.ImagesConfig{Scanning: &paused}, paused},
	}
	for name, tc := range cases {
		exporter(t, &telarkconfig.TelarkConfig{Images: tc.images})
		got, err := tcfghelper.ImagesScanning(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		testutil.Equal(t, name+": enabled", got.Enabled, tc.want.Enabled)
		testutil.Equal(t, name+": hours", got.RescanIntervalHours, tc.want.RescanIntervalHours)
	}
	exporter(t, nil)
	if _, err := tcfghelper.ImagesScanning(t.Context()); err == nil {
		t.Fatal("an unreadable config answered settings")
	}
}
