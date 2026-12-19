package publisher

import (
	"context"
	"crypto/rand"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"math/big"
	"os"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/resources/application"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	xwareredis "github.com/telark/telark/internal/x-ware/redis/stream"
	"github.com/telark/telark/services/discovery/internal/circuitbreaker"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var (
	// Held through the retries, so a newer update of the same application never lands before an older one.
	mu          sync.Mutex
	lg          = logger.GetLogger(constants.LoggerPrefixEventPublisher)
	errUnsigned = stderrors.New(string(constants.ErrUpdateUnsigned))
)

func PublishUpdate(ctx context.Context, rdb *redis.Client, event application.UpdateEvent) error {
	entry, err := signedUpdate(event)
	if err == nil {
		mu.Lock()
		defer mu.Unlock()
		err = circuitbreaker.ExecuteRedis(func() error { return attemptPublish(ctx, rdb, entry) })
	}
	if err != nil {
		err = fmt.Errorf(string(constants.ErrUpdatePublish), application.UpdatesStream, err)
		lg.Error(err.Error())
	}
	return err
}

// Redis is untrusted: the consumer applies only what verifies against the events key.
func signedUpdate(event application.UpdateEvent) (string, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrFailedMarshalPayload), err)
	}
	entry, ok := xauthz.SignRedisEntry(os.Getenv(apiconstants.EnvEventsSigningKey), application.UpdatesStream, string(payload))
	if !ok {
		return constants.EmptyString, errUnsigned
	}
	return entry, nil
}

func attemptPublish(ctx context.Context, rdb *redis.Client, entry string) error {
	stream := xwareredis.NewStreamClient(rdb)
	fields := map[string]any{application.UpdateField: entry}
	var lastErr error
	for attempt := range constants.UpdatePublishMaxRetries {
		_, lastErr = stream.PublishWithMaxLen(ctx, application.UpdatesStream, fields, application.UpdatesStreamMaxLen)
		if lastErr == nil {
			return nil
		}
		lg.Error(fmt.Sprintf(string(constants.ErrUpdatePublishRetry), attempt+constants.DefaultAddValue, constants.UpdatePublishMaxRetries, lastErr))
		if attempt < constants.UpdatePublishMaxRetries-constants.RetryBackoff {
			time.Sleep(retryDelay(attempt))
		}
	}
	return fmt.Errorf(string(constants.ErrUpdatePublishAfterAttempts), constants.UpdatePublishMaxRetries, lastErr)
}

func retryDelay(attempt int) time.Duration {
	base := constants.UpdatePublishRetryDelay
	if attempt >= constants.TwoValue {
		base *= constants.HighLoadBackoff
	}
	exp := min(time.Duration(1<<attempt)*base, constants.UpdatePublishMaxRetryDelay)
	var jitter time.Duration
	if n, err := rand.Int(rand.Reader, big.NewInt(int64(base))); err == nil {
		jitter = time.Duration(n.Int64())
	}
	return exp + jitter
}
