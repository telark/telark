package clients

import (
	"context"
	"time"

	"github.com/telark/telark/internal/api/base"
	notifclient "github.com/telark/telark/internal/api/clients/notifications"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/discovery/internal/constants"
)

const notifEmitTimeout = 3 * time.Second

type NotificationClient struct {
	client *notifclient.Client
}

func NewNotificationClient() *NotificationClient {
	cfg := &shared.ClientConfig{Timeout: notifEmitTimeout}
	return &NotificationClient{
		client: shared.NewTyped[notifclient.Client](base.Exporter, cfg),
	}
}

func (c *NotificationClient) Emit(ctx context.Context, n notifclient.Notification) error {
	return guardedStatusError(constants.ErrNotificationEmitFailed, func() *response.GenericResponse {
		return c.client.Emit(ctx, n)
	})
}
