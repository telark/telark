package startup

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	cfgclient "github.com/telark/telark/internal/api/clients/config"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var telarkConfigReady atomic.Bool

func EnsureTelarkConfigReadyAsync(ctx context.Context) {
	go waitUntilTelarkConfigReady(ctx)
}

func IsTelarkConfigReady() bool {
	return telarkConfigReady.Load()
}

func WaitForTelarkConfigReady(ctx context.Context) bool {
	if telarkConfigReady.Load() {
		return true
	}
	waitUntilTelarkConfigReady(ctx)
	return telarkConfigReady.Load()
}

func waitUntilTelarkConfigReady(ctx context.Context) {
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	loggedUnreachable := false
	for {
		if ctx.Err() != nil {
			return
		}
		cfg, err := cfgclient.NewClient().GetConfig()
		if err == nil && cfg != nil {
			if !telarkConfigReady.Load() {
				lg.Info(string(constants.InfoTelarkConfigAvailable))
			}
			telarkConfigReady.Store(true)
			return
		}
		if !loggedUnreachable {
			lg.Warn(fmt.Sprintf(string(constants.WarnTelarkConfigUnavailable),
				int(constants.TelarkConfigReadyRetryBackoff/time.Second), err))
			loggedUnreachable = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(constants.TelarkConfigReadyRetryBackoff):
		}
	}
}
