package telarkconfig

import (
	"context"
	"fmt"

	cfgclient "github.com/telark/telark/internal/api/clients/config"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// Read on each call, never cached: a changed reference must reach the registry reader's next cycle.
func RegistrySecret(context.Context) (*telarkconfig.SecretRef, error) {
	cfg, err := cfgclient.NewClient().GetConfig()
	if err != nil || cfg == nil {
		return nil, fmt.Errorf(string(constants.ErrRegistrySecretUnavailable), err)
	}
	if cfg.Images == nil {
		return nil, nil
	}
	return cfg.Images.RegistrySecret, nil
}
