package telarkconfig

import (
	"context"
	"fmt"

	cfgclient "github.com/telark/telark/internal/api/clients/config"
	imagedata "github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// ImagesScanning answers the defaults for a config without the section, as the scanner does without its key.
func ImagesScanning(context.Context) (*telarkconfig.ScanningConfig, error) {
	cfg, err := cfgclient.NewClient().GetConfig()
	if err != nil || cfg == nil {
		return nil, fmt.Errorf(string(constants.ErrImagesScanning), err)
	}
	if cfg.Images == nil || cfg.Images.Scanning == nil {
		return &telarkconfig.ScanningConfig{Enabled: true, RescanIntervalHours: imagedata.DefaultRescanHours}, nil
	}
	return cfg.Images.Scanning, nil
}
