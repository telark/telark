package rollback

import (
	"context"
	"errors"
	"fmt"

	globallogger "github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/coordination/leadergate"
)

var logger = globallogger.GetLogger(constants.LoggerPrefixRollbackController)

// Client init lives here because it can fail; the leader gating itself is the shared one.
func StartLeaderGated(ctx context.Context, isLeader func(context.Context) bool) error {
	kubeClient, err := k8sclient.InitKubernetesClient()
	if err != nil {
		logger.Error(fmt.Sprintf(string(constants.ErrRollbackKubeClientInitFailed), err))
		return err
	}
	if kubeClient == nil {
		return errors.New(string(constants.ErrRollbackKubeClientNil))
	}
	leadergate.Start(ctx, NewController(kubeClient), isLeader)
	return nil
}
