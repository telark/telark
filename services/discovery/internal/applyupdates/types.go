package applyupdates

import (
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/data/logger"
	appresource "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/internal/rest/response"
	xstream "github.com/telark/telark/internal/x-ware/redis/stream"
)

// The slice of the exporter's applications client an update needs.
type Client interface {
	PatchApplicationByName(name string, body map[string]any) *response.GenericResponse
	CreateApplication(app *appresource.Application) *response.GenericResponse
}

// The intervals are arguments, so tests run the real loops on short ones.
type Settings struct {
	Workers    int
	Poll       time.Duration
	Reclaim    time.Duration
	MinIdle    time.Duration
	RetryDelay time.Duration
}

type Service struct {
	rdb      *redis.Client
	stream   *xstream.StreamClient
	client   Client
	consumer string
	settings Settings
	log      *logger.CustomLogger
	queues   []chan redis.XMessage
	failing  atomic.Bool
}
