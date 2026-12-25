package core

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/applications/history/diff"
	"github.com/telark/telark/services/discovery/internal/core/applications/insights"
	"github.com/telark/telark/services/discovery/internal/core/applications/snapshot"
	"github.com/telark/telark/services/discovery/internal/publisher"
)

func PublishApplications(ctx context.Context, rdb *redis.Client, apps []application.Application, outcomes []diff.Outcome) {
	if rdb == nil {
		return
	}
	for i := range apps {
		app := &apps[i]
		if i < len(outcomes) && outcomes[i] == diff.OutcomeDeferred {
			continue
		}
		snapshot.NormalizeApplicationSnapshotTakenAt(app)
		payload := publishedPayload(app)
		authored := i < len(outcomes) && outcomes[i] == diff.OutcomeAuthored
		if !authored {
			stripUnauthoredHistory(payload)
		}
		event := application.UpdateEvent{Name: app.Name, Spec: payload}
		if err := publishWithRetry(ctx, rdb, event); err != nil {
			MarkPublishFailed(app)
			logger.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(
				fmt.Sprintf(string(constants.WarnApplicationPublishFailed), app.Name, constants.SnapshotWriteMaxAttempts, err))
			continue
		}
		MarkPublished(app)
		if authored {
			insights.Enqueue(app)
		}
	}
}

func publishWithRetry(ctx context.Context, rdb *redis.Client, event application.UpdateEvent) error {
	var lastErr error
	for attempt := constants.DefaultAddValue; attempt <= constants.SnapshotWriteMaxAttempts; attempt++ {
		lastErr = publisher.PublishUpdate(ctx, rdb, event)
		if lastErr == nil {
			return nil
		}
		if attempt < constants.SnapshotWriteMaxAttempts {
			time.Sleep(constants.SnapshotWriteRetryIntervalSec * time.Second)
		}
	}
	return lastErr
}

// The payload lands only if this publish succeeds, so it carries Published=True up front;
// app keeps its in-memory condition for the flush gates until the outcome is known.
func publishedPayload(app *application.Application) map[string]any {
	marked := *app
	marked.Conditions = slices.Clone(app.Conditions)
	MarkPublished(&marked)
	return applicationPayload(&marked)
}

func applicationPayload(app *application.Application) map[string]any {
	b, err := json.Marshal(app)
	if err != nil {
		return map[string]any{payloadKeyName: app.Name}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{payloadKeyName: app.Name}
	}
	replaceSnapshotsWithExplicitTakenAt(m, app)
	return m
}

// The CR is written with a JSON merge patch, so omitting the keys leaves the stored values
// untouched; echoing back a possibly stale read would overwrite a concurrent flush's history.
func stripUnauthoredHistory(m map[string]any) {
	delete(m, payloadKeyHistory)
	delete(m, payloadKeySnapshots)
}
