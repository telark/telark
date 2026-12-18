package applyupdates

import (
	"context"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/data/logger"
	appresource "github.com/telark/telark/internal/data/resources/application"
	xstream "github.com/telark/telark/internal/x-ware/redis/stream"
	xshared "github.com/telark/telark/internal/x-ware/shared"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func DefaultSettings() Settings {
	workers, err := xshared.GetEnvInt(xshared.EnvConfig{Key: constants.EnvApplyWorkers})
	if err != nil || workers <= constants.DefaultInitValue {
		workers = constants.ApplyWorkerCount
	}
	return Settings{
		Workers: workers, Poll: constants.ApplyPollInterval, Reclaim: constants.ApplyReclaimInterval,
		MinIdle: constants.ApplyReclaimMinIdle, RetryDelay: constants.ApplyRetryDelay,
	}
}

// consumer names this replica in the consumer group; the pod name keeps it unique.
func NewService(rdb *redis.Client, client Client, consumer string, settings Settings) *Service {
	queues := make([]chan redis.XMessage, settings.Workers)
	for i := range queues {
		queues[i] = make(chan redis.XMessage, constants.ApplyWorkerQueueSize)
	}
	return &Service{
		rdb: rdb, stream: xstream.NewStreamClient(rdb), client: client, consumer: consumer, settings: settings,
		log: logger.GetLogger(constants.LoggerPrefixApplyUpdates), queues: queues,
	}
}

// Returns once ctx ends and the workers have finished what was already read.
func (s *Service) Run(ctx context.Context) {
	var workers sync.WaitGroup
	for _, queue := range s.queues {
		workers.Go(func() {
			for msg := range queue {
				s.handle(ctx, msg)
			}
		})
	}
	s.consume(ctx)
	for _, queue := range s.queues {
		close(queue)
	}
	workers.Wait()
}

// New entries are read without blocking, so an idle consumer holds no pooled Redis connection.
func (s *Service) consume(ctx context.Context) {
	poll := time.NewTicker(s.settings.Poll)
	defer poll.Stop()
	reclaim := time.NewTicker(s.settings.Reclaim)
	defer reclaim.Stop()
	s.ensureGroup(ctx)
	// Before the first read: it trims what expired while no replica ran.
	s.reclaim(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			s.readNew(ctx)
		case <-reclaim.C:
			s.reclaim(ctx)
		}
	}
}

func (s *Service) readNew(ctx context.Context) {
	for ctx.Err() == nil {
		messages, err := s.stream.Consume(ctx, appresource.UpdatesStream, appresource.UpdatesGroup, s.consumer,
			constants.ApplyReadBatch, constants.StreamNoBlock)
		if err != nil {
			s.streamFailed(ctx, err)
			return
		}
		s.failing.Store(false)
		s.dispatch(ctx, messages)
		if len(messages) < constants.ApplyReadBatch {
			return
		}
	}
}

// An entry stays pending until it is applied or refused for good, so one whose replica died, or whose exporter was
// down, is taken again here.
func (s *Service) reclaim(ctx context.Context) {
	oldest := strconv.FormatInt(time.Now().Add(-constants.UpdateRetention).UnixMilli(), constants.IntBase10)
	if err := s.rdb.XTrimMinID(ctx, appresource.UpdatesStream, oldest).Err(); err != nil {
		s.streamFailed(ctx, err)
		return
	}
	messages, err := s.stream.ClaimStale(ctx, appresource.UpdatesStream, appresource.UpdatesGroup, s.consumer,
		s.settings.MinIdle, constants.ApplyReadBatch)
	if err != nil {
		s.streamFailed(ctx, err)
		return
	}
	s.dispatch(ctx, messages)
}

// Same application, same worker, so its updates apply in stream order.
func (s *Service) dispatch(ctx context.Context, messages []redis.XMessage) {
	for _, entry := range messages {
		hash := fnv.New32a()
		if event, err := readUpdate(entry); err == nil {
			_, _ = hash.Write([]byte(event.Name))
		}
		select {
		case s.queues[int(hash.Sum32())%len(s.queues)] <- entry:
		case <-ctx.Done():
			return
		}
	}
}

func (s *Service) ensureGroup(ctx context.Context) {
	if err := s.stream.EnsureConsumerGroup(ctx, appresource.UpdatesStream, appresource.UpdatesGroup); err != nil {
		s.log.Warn(fmt.Sprintf(constants.ErrUpdateGroup, err))
	}
}

// Logged once per outage. A group lost with Valkey's data is made again, from the stream's start.
func (s *Service) streamFailed(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if !s.failing.Swap(true) {
		s.log.Warn(fmt.Sprintf(constants.ErrUpdateStream, err))
	}
	if strings.Contains(err.Error(), constants.StreamNoGroupError) {
		s.ensureGroup(ctx)
	}
}
