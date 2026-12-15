package images

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func skips(conf *telarkconfig.ScanningConfig, repository string) bool {
	return slices.Contains(conf.SkipRegistries, strings.ToLower(registryHost(repository)))
}

// scanSummary reads one stored summary; nil says pending. The field is shared by every repository that holds the digest,
// so the one the scanner pulled it from, maybe in an excluded namespace, gives way to the one asked for.
func scanSummary(raw any, repository string) *imagedata.ScanSummary {
	// A field the hash lacks comes back nil, not a string.
	text, isText := raw.(string)
	if !isText {
		return nil
	}
	summary, ok := decode[imagedata.ScanSummary](text)
	if !ok {
		return nil
	}
	summary.Repository = repository
	switch summary.State {
	case imagedata.ScanScanned:
		if summary.Findings == nil {
			return nil
		}
	case imagedata.ScanFailed, imagedata.ScanUnsupported:
		summary.Findings = nil
	default:
		return nil
	}
	return &summary
}

// scanStates answers whether scanning is available and on, and one summary per image. Without the scanner it reads nothing.
func (c *Collector) scanStates(ctx context.Context, held []imagedata.RegistryImage) (ScanningData, []*imagedata.ScanSummary, error) {
	scans := make([]*imagedata.ScanSummary, len(held))
	if c.settings.Scanning == nil {
		return ScanningData{}, scans, nil
	}
	digests := make([]string, len(held))
	for i := range held {
		digests[i] = held[i].Digest
	}
	pipe := c.settings.Redis.Pipeline()
	stored := pipe.HGetAll(ctx, imagedata.ScanMetaKey)
	var found *goredis.SliceCmd
	if len(digests) > constants.DefaultInitValue {
		found = pipe.HMGet(ctx, imagedata.ScanSummaryKey, digests...)
	}
	// Last, since its redis.Nil is the pipeline's error only when the reads before it succeeded.
	raw := pipe.Get(ctx, imagedata.ScanSettingsKey)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, goredis.Nil) {
		return ScanningData{}, nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	// As the scanner reads it: a missing or unreadable copy means enabled.
	conf := telarkconfig.ScanningConfig{Enabled: true}
	if json.Unmarshal([]byte(raw.Val()), &conf) != nil {
		conf = telarkconfig.ScanningConfig{Enabled: true}
	}
	data := ScanningData{Available: true, Enabled: conf.Enabled}
	if len(stored.Val()) > constants.DefaultInitValue {
		data.Database = &imagedata.ScanMeta{}
		if err := stored.Scan(data.Database); err != nil {
			return ScanningData{}, nil, fmt.Errorf(string(constants.ErrImagesRead), err)
		}
	}
	for i := range held {
		scans[i] = scanSummary(found.Val()[i], held[i].Repository)
		if scans[i] == nil && skips(&conf, held[i].Repository) {
			scans[i] = &imagedata.ScanSummary{Repository: held[i].Repository, State: imagedata.ScanSkipped}
		}
	}
	return data, scans, nil
}

func (c *Collector) repositoryScans(ctx context.Context, data *RepositoryData) error {
	held := make([]imagedata.RegistryImage, len(data.Versions))
	for i := range data.Versions {
		held[i] = imagedata.RegistryImage{Repository: data.Repository, Digest: data.Versions[i].Digest}
	}
	scanning, scans, err := c.scanStates(ctx, held)
	for i := range scans {
		data.Versions[i].Scan = scans[i]
	}
	data.Scanning = scanning
	return err
}

func (c *Collector) applicationScans(ctx context.Context, data *ApplicationData) error {
	held := make([]imagedata.RegistryImage, len(data.Containers))
	for i := range data.Containers {
		held[i] = imagedata.RegistryImage{Repository: data.Containers[i].Repository, Digest: data.Containers[i].Digest}
	}
	scanning, scans, err := c.scanStates(ctx, held)
	for i := range scans {
		data.Containers[i].Scan = scans[i]
	}
	data.Scanning = scanning
	return err
}

// CompareScans answers the summaries of the two sides the inventory shows; b is empty when one version is read alone.
func (c *Collector) CompareScans(ctx context.Context, repository, a, b string) (*CompareScans, error) {
	held, err := c.held(ctx, repository, a, b)
	if err != nil {
		return nil, err
	}
	scanning, scans, err := c.scanStates(ctx, []imagedata.RegistryImage{{Repository: repository, Digest: a}, {Repository: repository, Digest: b}})
	if err != nil {
		return nil, err
	}
	data := &CompareScans{Scanning: scanning}
	for i, side := range []**imagedata.ScanSummary{&data.Scans.A, &data.Scans.B} {
		if held[i] {
			*side = scans[i]
		}
	}
	return data, nil
}

// held says which digests the inventory shows of a repository, behind the check Repository makes.
func (c *Collector) held(ctx context.Context, repository string, digests ...string) ([]bool, error) {
	excluded, mark, err := c.excluded(ctx)
	if err != nil {
		return nil, err
	}
	pipe := c.settings.Redis.Pipeline()
	// First, so a missing field's redis.Nil after it never hides its error.
	versions := pipe.HMGet(ctx, imagedata.RepositoryKey(repository), digests...)
	row := pipe.HGet(ctx, imagedata.SummaryKey, repository)
	collected := pipe.HGet(ctx, imagedata.MetaKey, imagedata.MetaExcluded)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, goredis.Nil) {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	_, ok := shown(row.Val(), collected.Val(), excluded, mark)
	held := make([]bool, len(digests))
	for i, version := range versions.Val() {
		held[i] = ok && version != nil
	}
	return held, nil
}

// listScans adds whether scanning is on and, per row, its versions by scan state.
func (c *Collector) listScans(ctx context.Context, data *ListData) error {
	held, err := c.heldVersions(ctx, data.Repositories)
	if err != nil {
		return err
	}
	scanning, scans, err := c.scanStates(ctx, held)
	if err != nil {
		return err
	}
	data.Scanning = scanning
	waiting, err := c.waiting(ctx, held, scans)
	if err != nil {
		return err
	}
	rollups := map[string]*imagedata.ScanRollup{}
	for i := range held {
		rollup := rollups[held[i].Repository]
		if rollup == nil {
			rollup = &imagedata.ScanRollup{}
			rollups[held[i].Repository] = rollup
		}
		tally(rollup, scans[i], waiting[i])
	}
	for i := range data.Repositories {
		data.Repositories[i].Scan = rollups[data.Repositories[i].Repository]
	}
	return nil
}

func tally(rollup *imagedata.ScanRollup, scan *imagedata.ScanSummary, waiting bool) {
	if scan == nil {
		if waiting {
			rollup.Pending++
		}
		return
	}
	switch scan.State {
	case imagedata.ScanScanned:
		rollup.Scanned++
		if rollup.Worst == nil || severer(&scan.Findings.Counts, &rollup.Worst.Counts) {
			rollup.Worst = scan.Findings
		}
	case imagedata.ScanFailed:
		rollup.Failed++
	case imagedata.ScanUnsupported:
		rollup.Unsupported++
	default:
		rollup.Skipped++
	}
}

func severer(a, b *imagedata.ScanCounts) bool {
	return cmp.Or(cmp.Compare(a.Critical, b.Critical), cmp.Compare(a.High, b.High), cmp.Compare(a.Medium, b.Medium),
		cmp.Compare(a.Low, b.Low), cmp.Compare(a.Unknown, b.Unknown)) > constants.DefaultInitValue
}

// heldVersions lists the digests of each row, sorted so the answer's ETag is stable; none without the scanner.
func (c *Collector) heldVersions(ctx context.Context, rows []imagedata.RepositorySummary) ([]imagedata.RegistryImage, error) {
	if c.settings.Scanning == nil {
		return nil, nil
	}
	var held []imagedata.RegistryImage
	for batch := range slices.Chunk(rows, constants.ImagesReadBatch) {
		pipe := c.settings.Redis.Pipeline()
		digests := make([]*goredis.StringSliceCmd, len(batch))
		for i := range batch {
			digests[i] = pipe.HKeys(ctx, imagedata.RepositoryKey(batch[i].Repository))
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
		}
		for i := range batch {
			for _, digest := range slices.Sorted(slices.Values(digests[i].Val())) {
				held = append(held, imagedata.RegistryImage{Repository: batch[i].Repository, Digest: digest})
			}
		}
	}
	return held, nil
}

// waiting says which versions without a summary a scan will come for: the collector queues only those addRunning takes.
// Only these records are read, since a list whose versions are all scanned needs none.
func (c *Collector) waiting(ctx context.Context, held []imagedata.RegistryImage, scans []*imagedata.ScanSummary) ([]bool, error) {
	pipe := c.settings.Redis.Pipeline()
	reads := map[int]*goredis.StringCmd{}
	for i := range held {
		if scans[i] == nil {
			reads[i] = pipe.HGet(ctx, imagedata.RepositoryKey(held[i].Repository), held[i].Digest)
		}
	}
	// A version a pass dropped since its digest was listed answers redis.Nil and waits for nothing.
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, goredis.Nil) {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	out := make([]bool, len(held))
	for i, read := range reads {
		version, _ := decode[imagedata.Version](read.Val())
		out[i] = scannable(&version)
	}
	return out, nil
}
