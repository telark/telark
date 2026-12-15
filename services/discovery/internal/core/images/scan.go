package images

import (
	"context"
	"errors"
	"fmt"
	"strings"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// syncScanning answers nil, which queues nothing, without a scanner and when the settings can't be read: the registries
// to skip are then unknown.
func (c *Collector) syncScanning(ctx context.Context) *telarkconfig.ScanningConfig {
	if c.settings.Scanning == nil {
		return nil
	}
	conf, err := c.settings.Scanning(ctx)
	if err == nil {
		err = c.storeScanning(ctx, marshal(conf))
	}
	if err != nil {
		c.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesScanSettings), err))
		return nil
	}
	return conf
}

func (c *Collector) storeScanning(ctx context.Context, wanted string) error {
	stored, err := c.settings.Redis.Get(ctx, imagedata.ScanSettingsKey).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return err
	}
	if stored == wanted {
		return nil
	}
	return c.settings.Redis.Set(ctx, imagedata.ScanSettingsKey, wanted, constants.DefaultInitValue).Err()
}

func scannable(v *imagedata.Version) bool {
	return !v.Local && v.Pods > constants.DefaultInitValue && imagedata.ValidDigest(v.Digest)
}

// addRunning keeps the versions the scanner can take: it drops a job the stored inventory lacks or whose digest isn't sha256.
func (st *passState) addRunning(repository string, versions []imagedata.Version, stored map[string]string) {
	for i := range versions {
		v := &versions[i]
		_, held := stored[v.Digest]
		if held && scannable(v) {
			st.running = append(st.running, imagedata.RegistryImage{Repository: repository, Digest: v.Digest})
		}
	}
}

func (c *Collector) queueScans(ctx context.Context, conf *telarkconfig.ScanningConfig, running []imagedata.RegistryImage) {
	if conf == nil || !conf.Enabled {
		return
	}
	queued, err := c.addJobs(ctx, conf, running)
	if err != nil {
		c.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesScanQueue), err))
		return
	}
	if queued > constants.DefaultInitValue {
		c.settings.Logger.Info(fmt.Sprintf(string(constants.InfImagesScanQueued), queued))
	}
}

// addJobs fills the stream only up to its bound and leaves the rest to a later pass: trimming would drop waiting jobs.
func (c *Collector) addJobs(ctx context.Context, conf *telarkconfig.ScanningConfig, running []imagedata.RegistryImage) (int, error) {
	rdb := c.settings.Redis
	// The stream is read first: a job leaves it once its summary is stored, so one that ends in between is in the second read.
	jobs, err := rdb.XRange(ctx, imagedata.ScanStream, constants.ImagesStreamStart, constants.ImagesStreamEnd).Result()
	if err != nil {
		return constants.DefaultInitValue, err
	}
	scanned, err := rdb.HKeys(ctx, imagedata.ScanSummaryKey).Result()
	if err != nil {
		return constants.DefaultInitValue, err
	}
	known := make(map[any]bool, len(jobs)+len(scanned))
	for i := range jobs {
		known[jobs[i].Values[imagedata.ScanFieldDigest]] = true
	}
	for _, digest := range scanned {
		known[digest] = true
	}
	skipped := make(map[string]bool, len(conf.SkipRegistries))
	for _, host := range conf.SkipRegistries {
		skipped[host] = true
	}
	queued, room := constants.DefaultInitValue, imagedata.MaxScanQueue-len(jobs)
	w := &writer{pipe: rdb.Pipeline()}
	for _, image := range running {
		// A pod's spec may write the host in capitals; the schema of skipRegistries takes lowercase only.
		if queued >= room || known[image.Digest] || skipped[strings.ToLower(registryHost(image.Repository))] {
			continue
		}
		known[image.Digest] = true
		queued++
		w.do(ctx, func(p goredis.Pipeliner) {
			p.XAdd(ctx, &goredis.XAddArgs{Stream: imagedata.ScanStream, Values: map[string]any{
				imagedata.ScanFieldRepository: image.Repository, imagedata.ScanFieldDigest: image.Digest,
			}})
		})
	}
	w.flush(ctx)
	return queued, w.err
}
