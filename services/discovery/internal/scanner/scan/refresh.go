package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
)

// refresh updates the database, then matches every stored SBOM that an older one was read against. A failed download
// is tried again sooner, and the matches still catch up with the database on the volume.
func (s *Service) refresh(ctx context.Context, interval time.Duration) error {
	started := time.Now()
	state := constants.MetaDBStateOK
	next := interval
	if err := s.settings.Engine.Refresh(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRefresh), err))
		state, next = engine.ReasonOf(err), min(interval, constants.RefreshRetry)
	}
	databaseAt := s.settings.Engine.DatabaseAt()
	matched, versions, err := s.catchUp(ctx, databaseAt)
	if err != nil {
		return err
	}
	if matched > constants.DefaultInitValue {
		built := time.Unix(databaseAt, constants.DefaultInitValue).UTC().Format(time.RFC3339)
		s.settings.Logger.Info(fmt.Sprintf(string(constants.InfoRefreshed), built, matched, time.Since(started).Round(time.Second)))
	}
	err = s.settings.Redis.HSet(ctx, imagedata.ScanMetaKey, imagedata.ScanMeta{
		Engine: s.settings.EngineName, DBState: state, DBUpdatedAt: databaseAt, DBCheckedAt: started.Unix(), Versions: versions,
	}).Err()
	if err == nil {
		s.nextAt = started.Add(next)
	}
	return err
}

// catchUp brings the volume and the summaries in line with the inventory and the database: versions that left go,
// stale ones are matched again, and a failed one or one whose SBOM the volume lost is queued again.
func (s *Service) catchUp(ctx context.Context, databaseAt int64) (matched, versions int, err error) {
	summaries, err := s.summaries(ctx)
	if err != nil {
		return matched, versions, err
	}
	stored, err := s.settings.Store.Digests()
	if err != nil {
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnStore), err))
	}
	complete, err := s.inventoryComplete(ctx)
	if err != nil {
		return matched, versions, err
	}
	for _, digest := range slices.Compact(slices.Sorted(slices.Values(slices.AppendSeq(stored, maps.Keys(summaries))))) {
		if ctx.Err() != nil {
			return matched, versions, ctx.Err()
		}
		again, err := s.settle(ctx, digest, summaries[digest], databaseAt, complete)
		if err != nil {
			return matched, versions, err
		}
		if again {
			matched++
		}
	}
	stored, _ = s.settings.Store.Digests()
	return matched, len(stored), nil
}

func (s *Service) settle(
	ctx context.Context, digest string, summary imagedata.ScanSummary, databaseAt int64, complete bool,
) (matched bool, err error) {
	// The volume outlives a Valkey that lost its keys: the report names the repository then.
	report, err := s.settings.Store.Report(digest)
	if err != nil {
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnStore), err))
	}
	if report != nil {
		summary = report.Summary
	}
	image := imagedata.RegistryImage{Repository: summary.Repository, Digest: digest}
	held, err := s.held(ctx, image)
	if err != nil {
		return false, err
	}
	switch {
	case !held && complete:
		return false, s.forget(ctx, digest)
	case !held:
		return false, nil
	case !s.settings.Store.HasSBOM(digest):
		// An image that was too large still is: only a person asks for it again.
		if summary.Reason == imagedata.RegistryTooLarge {
			return false, nil
		}
		_, err := s.Queue(ctx, image)
		return false, err
	case report != nil && report.Summary.DBUpdatedAt == databaseAt:
		return false, s.publish(ctx, digest, &report.Summary)
	}
	return true, s.match(ctx, image)
}

func (s *Service) forget(ctx context.Context, digest string) error {
	if err := s.settings.Store.Remove(digest); err != nil {
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnStore), err))
	}
	return s.settings.Redis.HDel(ctx, imagedata.ScanSummaryKey, digest).Err()
}

func (s *Service) summaries(ctx context.Context) (map[string]imagedata.ScanSummary, error) {
	raw, err := s.settings.Redis.HGetAll(ctx, imagedata.ScanSummaryKey).Result()
	if err != nil {
		return nil, err
	}
	out := make(map[string]imagedata.ScanSummary, len(raw))
	for digest, text := range raw {
		var summary imagedata.ScanSummary
		// One that does not parse keeps its digest, so it is settled like any other.
		_ = json.Unmarshal([]byte(text), &summary)
		out[digest] = summary
	}
	return out, nil
}

// inventoryComplete holds once discovery finished a whole pass: before that a missing version says nothing.
func (s *Service) inventoryComplete(ctx context.Context) (bool, error) {
	complete, err := s.settings.Redis.HGet(ctx, imagedata.MetaKey, imagedata.MetaComplete).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return false, err
	}
	return complete == constants.CompletePass, nil
}
