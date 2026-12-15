package telarkconfig

import (
	"context"
	"fmt"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	cfgclient "github.com/telark/telark/internal/rest/clients/config"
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
