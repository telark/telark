package images

import (
	"context"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func New(settings Settings) *Collector {
	return &Collector{settings: settings}
}

func (c *Collector) Run(ctx context.Context) {
	ticker := time.NewTicker(c.settings.Interval)
	defer ticker.Stop()
	for {
		c.Pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass lists every Running pod and writes the inventory. A pass that could not read the excluded namespaces or
// every page writes and prunes nothing, so a partial view never replaces the stored one.
func (c *Collector) Pass(ctx context.Context) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, constants.ImagesPassTimeout)
	defer cancel()
	scanning := c.syncScanning(ctx)
	excluded, err := c.settings.Excluded(ctx)
	if err != nil {
		c.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesPassSkipped), err))
		return
	}
	agg := newAggregate(excluded)
	agg.readings = c.readings(ctx)
	if err := kimages.ListRunningPods(ctx, c.settings.Kube, constants.ImagesPodPageSize, agg.addPage); err != nil {
		c.incomplete(ctx, fmt.Sprintf(string(constants.WarnImagesPassIncomplete), err))
		return
	}
	running, err := c.write(ctx, agg, start, excludedMark(excluded))
	if err != nil {
		c.incomplete(ctx, fmt.Sprintf(string(constants.ErrImagesWriteFailed), err))
		return
	}
	c.queueScans(ctx, scanning, running)
}

// Best effort: with Valkey down the analyzer sees lastPassAt go stale instead.
func (c *Collector) incomplete(ctx context.Context, warning string) {
	c.settings.Logger.Warn(warning)
	c.settings.Redis.HSet(ctx, imagedata.MetaKey, imagedata.MetaComplete, false)
}

func (c *Collector) write(ctx context.Context, agg *aggregate, start time.Time, mark string) ([]imagedata.RegistryImage, error) {
	st := newPassState(start, c.settings.Retention)
	stored, err := c.settings.Redis.HGet(ctx, imagedata.MetaKey, imagedata.MetaExcluded).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return nil, fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	// Stored versions and rows mix every namespace they were seen in, so another excluded list starts them over.
	st.rebuild = stored != mark
	st.owners = c.owners()
	containers, err := c.mergeContainers(ctx, agg, st)
	if err != nil {
		return nil, err
	}
	w := &writer{pipe: c.settings.Redis.Pipeline()}
	if err := c.syncRepositories(ctx, agg, st, w); err != nil {
		return nil, err
	}
	live := make(map[string]bool, len(containers))
	for i := range containers {
		live[containers[i].key] = w.sync(ctx, &containers[i], st.retention)
	}
	st.syncMoved(ctx, w)
	w.flush(ctx)
	if w.err != nil {
		return nil, w.err
	}
	if err := c.pruneWorkloads(ctx, live); err != nil {
		return nil, err
	}
	meta := imagedata.Meta{
		LastPassAt: st.now, Pods: agg.pods, Containers: agg.containers, Unresolved: agg.unresolved,
		DurationMs: time.Since(start).Milliseconds(), Complete: true, Truncated: st.truncated || w.truncated, Excluded: mark,
	}
	if err := c.writeMeta(ctx, &meta); err != nil {
		return nil, err
	}
	c.settings.Logger.Info(fmt.Sprintf(string(constants.InfImagesPass), meta.Pods, meta.Containers, meta.Unresolved,
		meta.Truncated, meta.DurationMs))
	return st.running, nil
}
