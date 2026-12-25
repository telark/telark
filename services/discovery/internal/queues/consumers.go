package queues

import (
	"cmp"
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/discovery/internal/applyupdates"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/webhooks"
)

// Every replica runs both loops: the consumer groups share the entries out, so no leader is needed.
func (c *Consumers) Start(rdb *redis.Client, replicaID string) {
	c.once.Do(func() {
		var ctx context.Context
		ctx, c.cancel = context.WithCancel(context.Background())
		consumer := cmp.Or(replicaID, constants.ServiceIDDiscovery)
		updates := applyupdates.NewService(rdb, clients.NewApplicationUpdateClient(), consumer, applyupdates.DefaultSettings())
		deliveries := webhooks.NewService(
			rdb, constants.WebhookTargetsFile, consumer,
			constants.WebhookReloadInterval, constants.WebhookPollInterval, constants.WebhookRetryScanInterval,
		)
		c.loops.Go(func() { updates.Run(ctx) })
		c.loops.Go(func() { deliveries.Run(ctx) })
	})
}

// Stop ends the reads at once; the returned wait gives what was already read until timeout, counted from Stop.
func (c *Consumers) Stop(timeout time.Duration) (wait func()) {
	deadline := time.After(timeout)
	// Spends the once, so a bootstrap still waiting for Valkey starts nothing after this.
	c.once.Do(func() { c.cancel = func() { /* nothing was started */ } })
	c.cancel()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		c.loops.Wait()
	}()
	return func() {
		select {
		case <-drained:
		case <-deadline:
			logger.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(constants.WarnApplyDrainTimeout)
		}
	}
}
