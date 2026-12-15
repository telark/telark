package images

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// decode skips a value over the cap or one that is not the record's JSON, on every read.
func decode[T any](raw string) (T, bool) {
	var v T
	if len(raw) > imagedata.MaxValueBytes {
		return v, false
	}
	return v, json.Unmarshal([]byte(raw), &v) == nil
}

// The records are plain structs, which json.Marshal never refuses.
func marshal(record any) string {
	raw, _ := json.Marshal(record)
	return string(raw)
}

// encode drops a record over the value cap and marks the pass truncated.
func (st *passState) encode(desired map[string]string, field string, record any) {
	raw := marshal(record)
	if len(raw) > imagedata.MaxValueBytes {
		st.truncated = true
		return
	}
	desired[field] = raw
}

func diff(key string, stored, desired map[string]string) hashSync {
	h := hashSync{key: key, set: map[string]string{}}
	for field, value := range desired {
		h.size += len(value)
		if stored[field] != value {
			h.set[field] = value
		}
	}
	for field := range stored {
		if _, kept := desired[field]; !kept {
			h.del = append(h.del, field)
		}
	}
	return h
}

func (w *writer) do(ctx context.Context, queue func(goredis.Pipeliner)) {
	queue(w.pipe)
	w.queued++
	if w.queued >= constants.ImagesReadBatch {
		w.flush(ctx)
	}
}

func (w *writer) flush(ctx context.Context) {
	if w.queued == constants.DefaultInitValue {
		return
	}
	w.queued = constants.DefaultInitValue
	if _, err := w.pipe.Exec(ctx); err != nil && w.err == nil {
		w.err = fmt.Errorf(string(constants.ErrImagesStore), err)
	}
}

// apply rewrites only the changed fields and renews the key's TTL in the same batch.
func (w *writer) apply(ctx context.Context, h *hashSync, ttl time.Duration) {
	w.do(ctx, func(p goredis.Pipeliner) {
		if len(h.set) > constants.DefaultInitValue {
			p.HSet(ctx, h.key, h.set)
		}
		if len(h.del) > constants.DefaultInitValue {
			p.HDel(ctx, h.key, h.del...)
		}
		p.Expire(ctx, h.key, ttl)
	})
}

// sync drops a hash that keeps nothing or no longer fits the pass's byte budget, and reports whether it was kept.
func (w *writer) sync(ctx context.Context, h *hashSync, ttl time.Duration) bool {
	fits := w.bytes+h.size <= imagedata.MaxPassBytes
	if h.size == constants.DefaultInitValue || !fits {
		w.truncated = w.truncated || !fits
		w.do(ctx, func(p goredis.Pipeliner) { p.Del(ctx, h.key) })
		return false
	}
	w.bytes += h.size
	w.apply(ctx, h, ttl)
	return true
}

// readHashes reads the hashes in pipelined batches and hands each one to fn before the next batch is read.
func readHashes(ctx context.Context, rdb *goredis.Client, keys []string, fn func(i int, fields map[string]string)) error {
	read := constants.DefaultInitValue
	for batch := range slices.Chunk(keys, constants.ImagesReadBatch) {
		pipe := rdb.Pipeline()
		cmds := make([]*goredis.MapStringStringCmd, len(batch))
		for i, key := range batch {
			cmds[i] = pipe.HGetAll(ctx, key)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return fmt.Errorf(string(constants.ErrImagesStore), err)
		}
		for i, cmd := range cmds {
			fn(read+i, cmd.Val())
		}
		read += len(batch)
	}
	return nil
}

// mergeContainers reads the stored workload hashes and merges this pass into them; the writes wait until the
// repositories are written, which rank first under the byte budget.
func (c *Collector) mergeContainers(ctx context.Context, agg *aggregate, st *passState) ([]hashSync, error) {
	entries, cut := agg.cappedContainers()
	st.truncated = st.truncated || cut
	var order []workloadKey
	var keys []string
	fields := map[workloadKey][]string{}
	for _, e := range entries {
		if _, seen := fields[e.workload]; !seen {
			order = append(order, e.workload)
			keys = append(keys, imagedata.WorkloadKey(e.workload.namespace, e.workload.kind, e.workload.name))
		}
		fields[e.workload] = append(fields[e.workload], e.field)
	}
	out := make([]hashSync, constants.DefaultInitValue, len(keys))
	err := readHashes(ctx, c.settings.Redis, keys, func(i int, stored map[string]string) {
		wk := order[i]
		desired := make(map[string]string, len(fields[wk]))
		for _, field := range fields[wk] {
			var prev *imagedata.ContainerImage
			if s, ok := decode[imagedata.ContainerImage](stored[field]); ok {
				prev = &s
			}
			st.encode(desired, field, st.mergeContainer(wk, prev, agg.record(wk, agg.workloads[wk][field])))
		}
		out = append(out, diff(keys[i], stored, desired))
	})
	return out, err
}

// syncRepositories writes each kept repository's versions, its list row and its new history, most pods first.
func (c *Collector) syncRepositories(ctx context.Context, agg *aggregate, st *passState, w *writer) error {
	rdb := c.settings.Redis
	storedSum, err := rdb.HGetAll(ctx, imagedata.SummaryKey).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	kept, dropped := agg.cappedRepositories(storedSum)
	for _, repository := range dropped {
		st.truncated = st.truncated || agg.repos[repository] != nil
		w.do(ctx, func(p goredis.Pipeliner) { p.Del(ctx, imagedata.RepositoryKey(repository)) })
	}
	keys := make([]string, len(kept))
	for i, repository := range kept {
		keys[i] = imagedata.RepositoryKey(repository)
	}
	rows := make([]imagedata.RepositorySummary, constants.DefaultInitValue, len(kept))
	oldest := make([]string, constants.DefaultInitValue, len(kept))
	err = readHashes(ctx, rdb, keys, func(i int, stored map[string]string) {
		repository := kept[i]
		versions, cut := cappedVersions(st.mergeVersions(repository, agg.repos[repository], st.kept(stored)))
		st.truncated = st.truncated || cut
		desired := make(map[string]string, len(versions))
		for j := range versions {
			st.encode(desired, versions[j].Digest, versions[j])
		}
		h := diff(keys[i], stored, desired)
		if !w.sync(ctx, &h, st.retention) {
			return
		}
		st.addRunning(repository, versions, desired)
		row, field := st.summarize(repository, agg.repos[repository], st.kept(storedSum)[repository], versions)
		rows, oldest = append(rows, row), append(oldest, field)
		st.pushHistory(ctx, w, repository)
	})
	if err != nil {
		return err
	}
	c.dateOldest(ctx, rows, oldest)
	desiredSum := make(map[string]string, len(rows))
	for i := range rows {
		st.encode(desiredSum, rows[i].Repository, rows[i])
	}
	sum := diff(imagedata.SummaryKey, storedSum, desiredSum)
	w.apply(ctx, &sum, st.retention)
	return nil
}

// dateOldest dates each row's oldest running version by its build where the registry reader has read it, in one read.
func (c *Collector) dateOldest(ctx context.Context, rows []imagedata.RepositorySummary, fields []string) {
	wanted := slices.DeleteFunc(slices.Clone(fields), func(field string) bool { return field == constants.EmptyString })
	if len(wanted) == constants.DefaultInitValue {
		return
	}
	// The age is display only: a failed read keeps first seen rather than failing the pass.
	stored, _ := c.settings.Redis.HMGet(ctx, imagedata.RegistryKey, wanted...).Result()
	built := make(map[string]int64, len(stored))
	for i, raw := range stored {
		// A field the hash lacks comes back nil, not a string.
		if text, isText := raw.(string); isText {
			if meta, ok := decode[imagedata.RegistryMeta](text); ok && meta.Created > constants.DefaultInitValue {
				built[wanted[i]] = meta.Created
			}
		}
	}
	for i := range rows {
		if created, ok := built[fields[i]]; ok {
			rows[i].OldestSince = created
		}
	}
}

// kept is what a pass may merge from: nothing when it rebuilds, though the stored fields are still diffed and dropped.
func (st *passState) kept(stored map[string]string) map[string]string {
	if st.rebuild {
		return nil
	}
	return stored
}

func (st *passState) pushHistory(ctx context.Context, w *writer, repository string) {
	events := st.events[repository]
	if len(events) == constants.DefaultInitValue {
		return
	}
	values := make([]any, len(events))
	for i := range events {
		values[i] = marshal(events[i])
	}
	key := imagedata.HistoryKey(repository)
	w.do(ctx, func(p goredis.Pipeliner) {
		p.LPush(ctx, key, values...)
		p.LTrim(ctx, key, constants.DefaultInitValue, imagedata.MaxHistoryEvents-constants.DefaultAddValue)
		p.Expire(ctx, key, imagedata.HistoryTTL)
	})
}

// syncMoved records the workloads whose tag moved in this pass and bounds the set by age, then by rank.
func (st *passState) syncMoved(ctx context.Context, w *writer) {
	members := make([]goredis.Z, constants.DefaultInitValue, len(st.moved))
	for member := range st.moved {
		members = append(members, goredis.Z{Score: float64(st.now), Member: member})
	}
	oldest := strconv.FormatInt(st.now-int64(imagedata.MovedWindow/time.Second), constants.IntBase10)
	w.do(ctx, func(p goredis.Pipeliner) {
		if len(members) > constants.DefaultInitValue {
			p.ZAdd(ctx, imagedata.MovedKey, members...)
		}
		p.ZRemRangeByScore(ctx, imagedata.MovedKey, constants.ImagesScoreMin, oldest)
		p.ZRemRangeByRank(ctx, imagedata.MovedKey, constants.DefaultInitValue, -imagedata.MaxMovedEntries-constants.DefaultAddValue)
		p.Expire(ctx, imagedata.MovedKey, imagedata.MovedWindow)
	})
}

// pruneWorkloads deletes the hash of every workload this pass did not keep, so one scaled to zero leaves no
// stale `newer` or `tagMovedAt` behind.
func (c *Collector) pruneWorkloads(ctx context.Context, live map[string]bool) error {
	var stale []string
	pattern := imagedata.WorkloadKeyPrefix + constants.Wildcard
	iter := c.settings.Redis.Scan(ctx, constants.DefaultInitValue, pattern, constants.ImagesScanCount).Iterator()
	for key := range iter.Vals(ctx) {
		if !live[key] {
			stale = append(stale, key)
		}
	}
	if err := iter.Err(); err != nil {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	w := &writer{pipe: c.settings.Redis.Pipeline()}
	for _, key := range stale {
		w.do(ctx, func(p goredis.Pipeliner) { p.Del(ctx, key) })
	}
	w.flush(ctx)
	return w.err
}

func (c *Collector) writeMeta(ctx context.Context, meta *imagedata.Meta) error {
	pipe := c.settings.Redis.Pipeline()
	pipe.HSet(ctx, imagedata.MetaKey, meta)
	pipe.Expire(ctx, imagedata.MetaKey, c.settings.Retention)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf(string(constants.ErrImagesStore), err)
	}
	return nil
}

func readMeta(ctx context.Context, rdb *goredis.Client) (imagedata.Meta, error) {
	var meta imagedata.Meta
	if err := rdb.HGetAll(ctx, imagedata.MetaKey).Scan(&meta); err != nil {
		return meta, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	return meta, nil
}
