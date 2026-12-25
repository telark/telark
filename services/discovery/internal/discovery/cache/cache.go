package cache

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
	insightsdata "github.com/telark/telark/internal/api/insights"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func CacheKey(namespace, name string) string {
	return insightsdata.DocumentKey(namespace, name)
}

// One MGET for every key; an entry is nil when absent, undecodable, or when Valkey is unreachable.
func GetInsights(ctx context.Context, rdb *redis.Client, keys []string) []*application.AppInsights {
	out := make([]*application.AppInsights, len(keys))
	if len(keys) == constants.DefaultInitValue {
		return out
	}
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	if rdb == nil {
		lg.Warn(MsgRedisClientNil)
		return out
	}
	values, err := rdb.MGet(ctx, keys...).Result()
	if err != nil {
		lg.Warn(fmt.Sprintf(MsgCacheGetFailed, len(keys), err))
		return out
	}
	for i, v := range values {
		if raw, ok := v.(string); ok {
			out[i] = Decode(keys[i], raw)
		}
	}
	return out
}

// Nil for an undecodable or legacy-shaped document: callers treat both as absent.
func Decode(key, raw string) *application.AppInsights {
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	var doc application.AppInsights
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		lg.Warn(fmt.Sprintf(MsgCacheDeserializeFailed, key, err, len(raw)))
		return nil
	}
	if doc.Version == constants.DefaultInitValue && doc.LastRun.Status == constants.EmptyString {
		lg.Warn(fmt.Sprintf(MsgCacheDeserializeFailed, key, MsgLegacyDocument, len(raw)))
		return nil
	}
	return &doc
}
