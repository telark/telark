package images

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var (
	registryStates = []string{
		imagedata.RegistryOK, imagedata.RegistryAuth, imagedata.RegistryMissing, imagedata.RegistryUnreachable,
		imagedata.RegistryTooLarge, imagedata.RegistryInvalid,
	}
	accessStates = []string{
		imagedata.AccessUnset, imagedata.AccessGranted, imagedata.AccessNotGranted, imagedata.AccessNotFound,
		imagedata.AccessInvalid, imagedata.AccessError,
	}
)

func registryHost(repository string) string {
	host, _, _ := strings.Cut(repository, constants.RegistryPathSeparator)
	return host
}

// RegistryWork names the Secret to sign in with and one running version per registry host that still lacks its
// metadata, and drops the metadata of versions the inventory no longer holds.
func (c *Collector) RegistryWork(ctx context.Context) (*imagedata.RegistryWork, error) {
	secret, err := c.settings.RegistrySecret(ctx)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	work := &imagedata.RegistryWork{Secret: secret, Images: []imagedata.RegistryImage{}}
	rdb := c.settings.Redis
	pipe := rdb.Pipeline()
	listed := pipe.HKeys(ctx, imagedata.SummaryKey)
	held := pipe.HGetAll(ctx, imagedata.RegistryKey)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	repositories, stored := slices.Sorted(slices.Values(listed.Val())), held.Val()
	keys := make([]string, len(repositories))
	for i, repository := range repositories {
		keys[i] = imagedata.RepositoryKey(repository)
	}
	known := map[string]bool{}
	hosts := map[string]bool{}
	issued := []string{}
	retryBeforeSec := time.Now().Add(-imagedata.RegistryRetryAfter).Unix()
	err = readHashes(ctx, rdb, keys, func(i int, versions map[string]string) {
		host := registryHost(repositories[i])
		for _, digest := range slices.Sorted(maps.Keys(versions)) {
			field := imagedata.RegistryField(repositories[i], digest)
			known[field] = true
			if !hosts[host] && len(work.Images) < imagedata.MaxRegistryBatch && wanted(versions[digest], stored[field], retryBeforeSec) {
				hosts[host] = true
				work.Images = append(work.Images, imagedata.RegistryImage{Repository: repositories[i], Digest: digest})
				issued = append(issued, field)
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if err := rdb.Set(ctx, imagedata.RegistryIssuedKey, marshal(issued), imagedata.RegistryIssuedTTL).Err(); err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	gone := slices.DeleteFunc(slices.Collect(maps.Keys(stored)), func(field string) bool { return known[field] })
	if len(gone) > constants.DefaultInitValue {
		rdb.HDel(ctx, imagedata.RegistryKey, gone...)
	}
	return work, nil
}

// Pullable keeps the repositories a scan may pull: the inventory holds them and skipRegistries doesn't name their registry.
func (c *Collector) Pullable(ctx context.Context, asked []string) (*imagedata.ScanPulls, error) {
	if c.settings.Scanning == nil {
		return nil, ErrScannerOff
	}
	conf, err := c.settings.Scanning(ctx)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	listed, err := c.settings.Redis.HKeys(ctx, imagedata.SummaryKey).Result()
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	return &imagedata.ScanPulls{Repositories: slices.DeleteFunc(asked, func(repository string) bool {
		return skips(conf, repository) || !slices.Contains(listed, repository)
	})}, nil
}

// wanted holds for a running registry version that was never read, or that failed more than RegistryRetryAfter ago.
func wanted(rawVersion, rawMeta string, retryBeforeSec int64) bool {
	version, _ := decode[imagedata.Version](rawVersion)
	if version.Local || version.Pods == constants.DefaultInitValue {
		return false
	}
	meta, read := decode[imagedata.RegistryMeta](rawMeta)
	return !read || (meta.State != imagedata.RegistryOK && meta.CheckedAt <= retryBeforeSec)
}

// IssuedRegistryWork names the versions of the last work list, none once RegistryIssuedTTL passed.
func (c *Collector) IssuedRegistryWork(ctx context.Context) ([]string, error) {
	raw, err := c.settings.Redis.Get(ctx, imagedata.RegistryIssuedKey).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	issued, _ := decode[[]string](raw)
	return issued, nil
}

// CheckRegistryReport refuses a report the reader could not have built from the last work list, issued.
func CheckRegistryReport(report *imagedata.RegistryReport, issued []string) error {
	if len(report.Results) > imagedata.MaxRegistryBatch {
		return fmt.Errorf(string(constants.ErrRegistryReportSize), imagedata.MaxRegistryBatch)
	}
	if !slices.Contains(accessStates, report.Access.State) {
		return errors.New(string(constants.ErrRegistryReportAccess))
	}
	for i := range report.Results {
		result := &report.Results[i]
		if !ValidRepository(result.Repository) || !imagedata.ValidDigest(result.Digest) {
			return fmt.Errorf(string(constants.ErrRegistryReportImage), i)
		}
		if !slices.Contains(registryStates, result.Meta.State) {
			return fmt.Errorf(string(constants.ErrRegistryReportState), i)
		}
		if !slices.Contains(issued, imagedata.RegistryField(result.Repository, result.Digest)) {
			return fmt.Errorf(string(constants.ErrRegistryReportUnissued), i)
		}
	}
	return nil
}

// plain keeps what a page can show of a string the image's author wrote: printable, on one line, bounded.
func plain(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return constants.RuneDropped
	}, text)
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

func cleanMeta(meta imagedata.RegistryMeta, nowSec int64) imagedata.RegistryMeta {
	if meta.State != imagedata.RegistryOK {
		return imagedata.RegistryMeta{State: meta.State, CheckedAt: nowSec}
	}
	source := plain(meta.Source, imagedata.MaxRegistryText)
	if !strings.HasPrefix(source, constants.RegistryScheme+constants.RegistryURLSchemeSeparator) {
		source = constants.EmptyString
	}
	return imagedata.RegistryMeta{
		State: meta.State, CheckedAt: nowSec, Created: max(meta.Created, constants.DefaultInitValue),
		SizeBytes: max(meta.SizeBytes, constants.DefaultInitValue),
		OS:        plain(meta.OS, imagedata.MaxRegistryPlatform), Arch: plain(meta.Arch, imagedata.MaxRegistryPlatform),
		Source: source, Revision: plain(meta.Revision, imagedata.MaxRegistryText),
		Authors: plain(meta.Authors, imagedata.MaxRegistryText),
	}
}

// StoreRegistryReport keeps the results of versions the inventory holds and the reader's access state. When the
// access changes, the versions that failed to authenticate are dropped so the next work list retries them.
func (c *Collector) StoreRegistryReport(ctx context.Context, report *imagedata.RegistryReport) error {
	rdb := c.settings.Redis
	nowSec := time.Now().Unix()
	held := make([]*goredis.BoolCmd, len(report.Results))
	pipe := rdb.Pipeline()
	previous := pipe.Get(ctx, imagedata.RegistryAccessKey)
	for i := range report.Results {
		held[i] = pipe.HExists(ctx, imagedata.RepositoryKey(report.Results[i].Repository), report.Results[i].Digest)
	}
	// A missing access key answers redis.Nil for the whole pipeline: the first report has none.
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, goredis.Nil) {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	access := imagedata.RegistryAccess{
		State: report.Access.State, Namespace: plain(report.Access.Namespace, imagedata.MaxRegistryText),
		Name: plain(report.Access.Name, imagedata.MaxRegistryText), CheckedAt: nowSec,
	}
	write := rdb.Pipeline()
	if before, _ := decode[imagedata.RegistryAccess](previous.Val()); before.State != access.State ||
		before.Namespace != access.Namespace || before.Name != access.Name {
		if err := c.retryAuthentication(ctx, write); err != nil {
			return err
		}
		c.settings.Logger.Info(fmt.Sprintf(string(constants.InfRegistryAccess), access.Namespace, access.Name, access.State))
	}
	for i := range report.Results {
		if held[i].Val() {
			result := &report.Results[i]
			write.HSet(ctx, imagedata.RegistryKey, imagedata.RegistryField(result.Repository, result.Digest),
				marshal(cleanMeta(result.Meta, nowSec)))
		}
	}
	write.Set(ctx, imagedata.RegistryAccessKey, marshal(access), imagedata.RegistryAccessTTL)
	if _, err := write.Exec(ctx); err != nil {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	return nil
}

func (c *Collector) retryAuthentication(ctx context.Context, write goredis.Pipeliner) error {
	stored, err := c.settings.Redis.HGetAll(ctx, imagedata.RegistryKey).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	for field, raw := range stored {
		if meta, _ := decode[imagedata.RegistryMeta](raw); meta.State == imagedata.RegistryAuth {
			write.HDel(ctx, imagedata.RegistryKey, field)
		}
	}
	return nil
}

// RegistryAccess answers Settings: the reference, the account to grant, and what the reader last saw of that
// reference. A state reported for another reference, or none in RegistryAccessTTL, reads as pending.
func (c *Collector) RegistryAccess(ctx context.Context) (*RegistryAccessData, error) {
	data := &RegistryAccessData{State: constants.RegistryStateOff, Namespace: c.settings.Namespace, ServiceAccount: c.settings.ReaderAccount}
	if data.ServiceAccount == constants.EmptyString {
		return data, nil
	}
	secret, err := c.settings.RegistrySecret(ctx)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	raw, err := c.settings.Redis.Get(ctx, imagedata.RegistryAccessKey).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	seen, _ := decode[imagedata.RegistryAccess](raw)
	data.Secret, data.State, data.CheckedAt = secret, constants.RegistryStatePending, seen.CheckedAt
	if seen.CheckedAt > constants.DefaultInitValue && sameSecret(secret, &seen) {
		data.State = seen.State
	}
	return data, nil
}

func sameSecret(secret *telarkconfig.SecretRef, seen *imagedata.RegistryAccess) bool {
	if secret == nil {
		return seen.State == imagedata.AccessUnset
	}
	return secret.Namespace == seen.Namespace && secret.Name == seen.Name && seen.State != imagedata.AccessUnset
}

// details adds what the repository read shows beyond the inventory: the order's distance, registry metadata and pulls.
func (c *Collector) details(ctx context.Context, data *RepositoryData) error {
	if data.OrderKnown = order(data.Versions); data.OrderKnown {
		behind(data.Versions)
	}
	if err := c.registryMeta(ctx, data); err != nil {
		return err
	}
	c.pulls(ctx, data)
	return nil
}

func (c *Collector) registryMeta(ctx context.Context, data *RepositoryData) error {
	if len(data.Versions) == constants.DefaultInitValue {
		return nil
	}
	fields := make([]string, len(data.Versions))
	for i := range data.Versions {
		fields[i] = imagedata.RegistryField(data.Repository, data.Versions[i].Digest)
	}
	stored, err := c.settings.Redis.HMGet(ctx, imagedata.RegistryKey, fields...).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	for i, raw := range stored {
		// A field the hash lacks comes back nil, not a string.
		if text, isText := raw.(string); isText {
			if meta, ok := decode[imagedata.RegistryMeta](text); ok {
				data.Versions[i].Registry = &meta
			}
		}
	}
	return nil
}

// RegistryPage derives the repository's page on its registry from the name alone: no call is made.
func RegistryPage(repository string) string {
	host, path, _ := strings.Cut(repository, constants.RegistryPathSeparator)
	switch host {
	case constants.RegistryDockerHub:
		if official, ok := strings.CutPrefix(path, constants.RegistryDockerLibrary); ok {
			return fmt.Sprintf(constants.RegistryPageDockerHubOfficial, official)
		}
		return fmt.Sprintf(constants.RegistryPageDockerHub, path)
	case constants.RegistryQuay:
		return fmt.Sprintf(constants.RegistryPageQuay, path)
	}
	return fmt.Sprintf(constants.RegistryPageDefault, repository)
}

// behind counts, for versions sorted newest first, how many newer ones each trails, from the newest one running.
func behind(versions []RepositoryVersion) {
	newest := slices.IndexFunc(versions, func(v RepositoryVersion) bool { return v.Running })
	for i := range versions {
		trails := max(i-max(newest, constants.DefaultInitValue), constants.DefaultInitValue)
		versions[i].Behind = &trails
	}
}
