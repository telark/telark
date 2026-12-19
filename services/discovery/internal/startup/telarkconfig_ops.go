package startup

import (
	"context"
	"fmt"
	"net/http"
	"time"

	cfgclient "github.com/telark/telark/internal/api/clients/config"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/internal/kcore/resources/core"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func PatchClusterVersionAsync(ctx context.Context) {
	go func() {
		lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
		lg.Info(string(constants.InfoClusterVersionPatchStarting))
		for attempt := constants.DefaultAddValue; attempt <= constants.ClusterVersionPatchMaxAttempts; attempt++ {
			if ctx.Err() != nil {
				return
			}

			err := doPatchClusterVersion(ctx, lg)
			if err == nil {
				return
			}

			if attempt == constants.ClusterVersionPatchMaxAttempts {
				lg.Error(fmt.Sprintf(string(constants.WarnClusterVersionPatchExhausted),
					constants.ClusterVersionPatchMaxAttempts, err))
				return
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(constants.ClusterVersionPatchRetryBackoff):
			}
		}
	}()
}

func doPatchClusterVersion(ctx context.Context, lg interface {
	Info(string)
	Warn(string)
	Error(string)
},
) error {
	if !WaitForTelarkConfigReady(ctx) {
		return ctx.Err()
	}
	ver, err := core.GetServerVersion()
	if err != nil || ver == nil {
		return fmt.Errorf(string(constants.WarnClusterVersionPatchFailed), err)
	}

	return ReportClusterVersion(ver.GitVersion, lg)
}

// Exported for tests: the version comes from the in-cluster client, which nothing off-cluster reaches.
func ReportClusterVersion(version string, lg interface{ Info(string) }) error {
	// A status field: the exporter routes the cluster view key to the TelarkConfig /status.
	resp := cfgclient.NewClient().PatchCluster(telarkconfig.Cluster{Version: version})
	if resp == nil || resp.Status != http.StatusOK {
		return fmt.Errorf(string(constants.WarnClusterVersionPatchFailedStatus), resp)
	}

	lg.Info(fmt.Sprintf(string(constants.InfoClusterVersionPatched), version))
	return nil
}
