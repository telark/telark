package images

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// ETag is the hash of the answer, so it also changes when the excluded namespaces do.
func ETag(data any) string {
	return fmt.Sprintf(constants.ImagesETagFormat, sha256.Sum256([]byte(marshal(data))))
}

func ValidRepository(name string) bool {
	ref, ok := kimages.ParseReference(name)
	return ok && len(name) <= constants.ImagesRepositoryMax && ref.Repository == name
}

// excludedMark names an excluded-namespace list whatever its order; a namespace name holds no space.
func excludedMark(excluded []string) string {
	sum := sha256.Sum256([]byte(strings.Join(slices.Sorted(slices.Values(excluded)), constants.SpaceSeparator)))
	return hex.EncodeToString(sum[:])
}

func (c *Collector) excluded(ctx context.Context) (set map[string]bool, mark string, err error) {
	list, err := c.settings.Excluded(ctx)
	if err != nil {
		return nil, constants.EmptyString, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	set = make(map[string]bool, len(list))
	for _, namespace := range list {
		set[namespace] = true
	}
	return set, excludedMark(list), nil
}

// visible reads a list row without its excluded namespaces; a row left with none is not shown.
func visible(raw string, excluded map[string]bool) (imagedata.RepositorySummary, bool) {
	row, ok := decode[imagedata.RepositorySummary](raw)
	row.Namespaces = slices.DeleteFunc(nonNil(row.Namespaces), func(namespace string) bool { return excluded[namespace] })
	row.Tags = nonNil(row.Tags)
	return row, ok && len(row.Namespaces) > constants.DefaultInitValue
}

// shown is the one check of what a caller may see of a repository: a visible row, collected under the current mark.
func shown(row, collected string, excluded map[string]bool, mark string) (imagedata.RepositorySummary, bool) {
	summary, ok := visible(row, excluded)
	return summary, ok && collected == mark
}

// List fails closed: without the excluded namespaces or Valkey it returns an error, never a partial list.
// A list collected under other excluded namespaces reads as not collected yet.
func (c *Collector) List(ctx context.Context) (*ListData, error) {
	data := &ListData{Enabled: c.settings.Interval > constants.DefaultInitValue, Repositories: []imagedata.RepositorySummary{}}
	if !data.Enabled {
		return data, c.listScans(ctx, data)
	}
	excluded, mark, err := c.excluded(ctx)
	if err != nil {
		return nil, err
	}
	meta, err := readMeta(ctx, c.settings.Redis)
	if err != nil {
		return nil, err
	}
	// Collected under another excluded list: nothing is shown until a pass has left the current one out.
	if meta.Excluded != mark {
		return data, c.listScans(ctx, data)
	}
	rows, err := c.settings.Redis.HGetAll(ctx, imagedata.SummaryKey).Result()
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	data.CollectedAt, data.Complete, data.Truncated, data.Unresolved = meta.LastPassAt, meta.Complete, meta.Truncated, meta.Unresolved
	for _, raw := range rows {
		if row, ok := visible(raw, excluded); ok {
			row.RegistryURL = RegistryPage(row.Repository)
			data.Repositories = append(data.Repositories, row)
		}
	}
	slices.SortFunc(data.Repositories, func(a, b imagedata.RepositorySummary) int {
		return strings.Compare(a.Repository, b.Repository)
	})
	if err := c.listHealth(ctx, data.Repositories); err != nil {
		return nil, err
	}
	return data, c.listScans(ctx, data)
}

// Repository returns nil for a repository the inventory does not hold, one whose namespaces are all excluded, and
// any repository collected under other excluded namespaces.
func (c *Collector) Repository(ctx context.Context, name string) (*RepositoryData, error) {
	excluded, mark, err := c.excluded(ctx)
	if err != nil {
		return nil, err
	}
	rdb := c.settings.Redis
	pipe := rdb.Pipeline()
	row := pipe.HGet(ctx, imagedata.SummaryKey, name)
	versions := pipe.HGetAll(ctx, imagedata.RepositoryKey(name))
	history := pipe.LRange(ctx, imagedata.HistoryKey(name), constants.DefaultInitValue, constants.DefaultReturnValue)
	meta := pipe.HGet(ctx, imagedata.MetaKey, imagedata.MetaLastPassAt)
	collected := pipe.HGet(ctx, imagedata.MetaKey, imagedata.MetaExcluded)
	// A missing field answers redis.Nil for the whole pipeline, so each read's own error decides.
	_, _ = pipe.Exec(ctx)
	if err := cmp.Or(versions.Err(), history.Err()); err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	summary, ok := shown(row.Val(), collected.Val(), excluded, mark)
	if !ok {
		return nil, nil
	}
	collectedAt, _ := meta.Int64()
	data := &RepositoryData{
		Repository: name, RegistryURL: RegistryPage(name), CollectedAt: collectedAt,
		Versions: []RepositoryVersion{}, History: []imagedata.DigestEvent{}, Pulls: []WorkloadPullSecrets{},
		Applications: summary.Applications, ApplicationsTotal: summary.ApplicationsTotal,
		OldestSince: summary.OldestSince, Lineup: summary.Lineup,
	}
	for _, raw := range versions.Val() {
		if v, ok := decode[imagedata.Version](raw); ok {
			v.Tags = nonNil(v.Tags)
			v.Workloads = slices.DeleteFunc(nonNil(v.Workloads), func(ref imagedata.WorkloadRef) bool { return excluded[ref.Namespace] })
			data.Versions = append(data.Versions, RepositoryVersion{Version: v, Running: v.Pods > constants.DefaultInitValue})
		}
	}
	for _, raw := range history.Val() {
		if event, ok := decode[imagedata.DigestEvent](raw); ok && !excluded[event.Namespace] {
			data.History = append(data.History, event)
		}
	}
	if err := c.details(ctx, data); err != nil {
		return nil, err
	}
	if err := c.versionHealth(ctx, data); err != nil {
		return nil, err
	}
	return data, c.repositoryScans(ctx, data)
}

// order sorts newest first by version when every version has a tag that parses and all share one flavor, and by
// lastSeen otherwise (then the most pods); it reports which of the two it used.
func order(versions []RepositoryVersion) bool {
	parsed := make(map[string]kimages.Version, len(versions))
	known := true
	for i := range versions {
		v, ok := highest(versions[i].Tags)
		known = known && ok && (i == constants.DefaultInitValue || v.Flavor == parsed[versions[constants.DefaultInitValue].Digest].Flavor)
		parsed[versions[i].Digest] = v
	}
	slices.SortFunc(versions, func(a, b RepositoryVersion) int {
		byVersion := constants.DefaultInitValue
		if known {
			byVersion = kimages.Compare(parsed[b.Digest], parsed[a.Digest])
		}
		return cmp.Or(byVersion, cmp.Compare(b.LastSeen, a.LastSeen), cmp.Compare(b.Pods, a.Pods), strings.Compare(a.Digest, b.Digest))
	})
	return known
}

func highest(tags []string) (kimages.Version, bool) {
	var best kimages.Version
	found := false
	for _, tag := range tags {
		if v, ok := kimages.VersionOf(tag); ok && (!found || kimages.Compare(v, best) > constants.DefaultInitValue) {
			best, found = v, true
		}
	}
	return best, found
}
