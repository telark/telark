package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/internal/x-ware/redis/stream"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

func New(settings Settings) *Service {
	return &Service{settings: settings, stream: stream.NewStreamClient(settings.Redis)}
}

// Run works alone: one job, or one refresh with its matches, at a time.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.Step(ctx); err != nil && ctx.Err() == nil {
			s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnValkey), err))
			pause(ctx, s.settings.Block)
		}
	}
}

// Step refreshes the database when that is due, then takes at most one job. While scanning is paused it only waits.
func (s *Service) Step(ctx context.Context) error {
	conf, err := s.Config(ctx)
	if err != nil {
		return err
	}
	if !conf.Enabled {
		pause(ctx, s.settings.Block)
		return nil
	}
	if !time.Now().Before(s.nextAt) {
		if err := s.refresh(ctx, time.Duration(conf.RescanIntervalHours)*time.Hour); err != nil {
			return err
		}
	}
	return s.take(ctx)
}

// Config reads what discovery copied from TelarkConfig. Without it, or with a value out of range, the defaults hold.
func (s *Service) Config(ctx context.Context) (telarkconfig.ScanningConfig, error) {
	conf := telarkconfig.ScanningConfig{Enabled: true}
	raw, err := s.settings.Redis.Get(ctx, imagedata.ScanSettingsKey).Bytes()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return conf, err
	}
	if err == nil && json.Unmarshal(raw, &conf) != nil {
		conf = telarkconfig.ScanningConfig{Enabled: true}
	}
	if conf.RescanIntervalHours <= constants.DefaultInitValue || conf.RescanIntervalHours > imagedata.MaxRescanHours {
		conf.RescanIntervalHours = imagedata.DefaultRescanHours
	}
	return conf, nil
}

// take finishes a job an earlier process left before it reads a new one: this worker is the group's only consumer.
func (s *Service) take(ctx context.Context) error {
	if err := s.stream.EnsureConsumerGroup(ctx, imagedata.ScanStream, imagedata.ScanGroup); err != nil {
		return err
	}
	jobs, err := s.stream.ClaimStale(ctx, imagedata.ScanStream, imagedata.ScanGroup, constants.Consumer,
		constants.DefaultInitValue, constants.SingleJob)
	if err == nil && len(jobs) == constants.DefaultInitValue {
		jobs, err = s.stream.Consume(ctx, imagedata.ScanStream, imagedata.ScanGroup, constants.Consumer, constants.SingleJob, s.settings.Block)
	}
	if err != nil {
		return err
	}
	for _, job := range jobs {
		image := imagedata.RegistryImage{
			Repository: text(job.Values[imagedata.ScanFieldRepository]), Digest: text(job.Values[imagedata.ScanFieldDigest]),
		}
		if err := s.work(ctx, image); err != nil {
			return err
		}
		pipe := s.settings.Redis.TxPipeline()
		pipe.XAck(ctx, imagedata.ScanStream, imagedata.ScanGroup, job.ID)
		pipe.XDel(ctx, imagedata.ScanStream, job.ID)
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Queue adds a version to the stream. held is false when the inventory lacks it.
func (s *Service) Queue(ctx context.Context, image imagedata.RegistryImage) (held bool, err error) {
	held, err = s.held(ctx, image)
	if err != nil || !held {
		return false, err
	}
	_, err = s.stream.PublishWithMaxLen(ctx, imagedata.ScanStream, map[string]any{
		imagedata.ScanFieldRepository: image.Repository, imagedata.ScanFieldDigest: image.Digest,
	}, imagedata.MaxScanQueue)
	return true, err
}

// held checks discovery's inventory: whatever else Valkey was made to hold, only an image that ran here is pulled.
func (s *Service) held(ctx context.Context, image imagedata.RegistryImage) (bool, error) {
	if !imagedata.ValidDigest(image.Digest) {
		return false, nil
	}
	return s.settings.Redis.HExists(ctx, imagedata.RepositoryKey(image.Repository), image.Digest).Result()
}

// A field the job lacks is nil: it reads as empty, which no inventory holds.
func text(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return constants.EmptyString
}

func pause(ctx context.Context, wait time.Duration) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
