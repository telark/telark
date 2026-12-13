package imageusage

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func field(n int64) string {
	return strconv.FormatInt(n, constants.IntBase10)
}

// trailing names the fields just past the retention: the hours or days a write may still find, short of an
// outage longer than the span, whose leftovers end with the key's expiry.
func trailing(current, keep, span int64) []string {
	out := make([]string, constants.DefaultInitValue, span)
	for n := current - keep - span; n < current-keep; n++ {
		out = append(out, field(n))
	}
	return out
}

// flush writes the current hour of every series. A final flush closes the hour: it also adds it to the day,
// drops the series nothing wrote for a retention, and judges the version changes for the analyzer.
func (s *Sampler) flush(ctx context.Context, now time.Time, final bool) error {
	ids := slices.Sorted(maps.Keys(s.series))
	if err := s.loadCarried(ctx, ids); err != nil {
		return err
	}
	buckets := make([]Bucket, len(ids))
	err := pipeline(ctx, s.settings.Redis, len(ids), func(pipe goredis.Pipeliner, i int) {
		acc := s.series[ids[i]]
		buckets[i] = acc.bucket()
		key, repository := imagedata.UsageHourlyKey(ids[i]), imagedata.UsageRepositoryKey(acc.info.repository)
		pipe.HSet(ctx, key, field(s.hour), buckets[i].Encode())
		pipe.Expire(ctx, key, s.settings.Hourly)
		if extra := acc.extraBucket(); extra != (Extra{}) {
			pipe.HSet(ctx, imagedata.UsageExtraKey(ids[i]), field(s.hour), extra.Encode())
			pipe.Expire(ctx, imagedata.UsageExtraKey(ids[i]), s.settings.Hourly)
		}
		pipe.SAdd(ctx, repository, ids[i])
		pipe.Expire(ctx, repository, s.settings.Hourly)
		pipe.ZAdd(ctx, imagedata.UsageIndexKey, goredis.Z{Score: float64(now.Unix()), Member: ids[i]})
		s.known[ids[i]] = now.Unix()
	})
	if err != nil || !final {
		return err
	}
	comparisons, err := s.judgeChanges(ctx, now, ids)
	return cmp.Or(err, s.rollDaily(ctx, ids, buckets), s.prune(ctx, now), s.score(ctx, now, ids, comparisons))
}

// loadCarried reads, once per series, the bucket an earlier leader wrote for the hour this term started in.
func (s *Sampler) loadCarried(ctx context.Context, ids []string) error {
	if !s.carry {
		return nil
	}
	pending := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return s.series[id].loaded })
	stored, extras := make([]*goredis.StringCmd, len(pending)), make([]*goredis.StringCmd, len(pending))
	err := pipeline(ctx, s.settings.Redis, len(pending), func(pipe goredis.Pipeliner, i int) {
		stored[i] = pipe.HGet(ctx, imagedata.UsageHourlyKey(pending[i]), field(s.hour))
		extras[i] = pipe.HGet(ctx, imagedata.UsageExtraKey(pending[i]), field(s.hour))
	})
	if err != nil {
		return err
	}
	for i, id := range pending {
		acc := s.series[id]
		acc.loaded = true
		if b, ok := DecodeBucket(stored[i].Val()); ok {
			acc.carried = &b
		}
		if x, ok := DecodeExtra(extras[i].Val()); ok {
			acc.carriedX = &x
		}
	}
	return nil
}

func (s *Sampler) rollDaily(ctx context.Context, ids []string, buckets []Bucket) error {
	day := s.hour / constants.HoursPerDay
	stored := make([]*goredis.StringCmd, len(ids))
	err := pipeline(ctx, s.settings.Redis, len(ids), func(pipe goredis.Pipeliner, i int) {
		stored[i] = pipe.HGet(ctx, imagedata.UsageDailyKey(ids[i]), field(day))
	})
	if err != nil {
		return err
	}
	hourly := trailing(s.hour, int64(s.settings.Hourly/time.Hour), constants.UsageHourlyTrim)
	daily := trailing(day, int64(s.settings.Daily/time.Hour)/constants.HoursPerDay, constants.UsageDailyTrim)
	return pipeline(ctx, s.settings.Redis, len(ids), func(pipe goredis.Pipeliner, i int) {
		total := buckets[i]
		if earlier, ok := DecodeBucket(stored[i].Val()); ok {
			total = merge(earlier, total)
		}
		key := imagedata.UsageDailyKey(ids[i])
		pipe.HSet(ctx, key, field(day), total.Encode())
		// A series lives as long as something writes it: its days go with its hours once it is idle for a retention.
		pipe.Expire(ctx, key, s.settings.Hourly)
		pipe.HDel(ctx, key, daily...)
		pipe.HDel(ctx, imagedata.UsageHourlyKey(ids[i]), hourly...)
		pipe.HDel(ctx, imagedata.UsageExtraKey(ids[i]), hourly...)
	})
}

func (s *Sampler) prune(ctx context.Context, now time.Time) error {
	idle, err := s.settings.Redis.ZRangeArgs(ctx, goredis.ZRangeArgs{
		Key: imagedata.UsageIndexKey, Start: constants.UsageScoreMin, Stop: field(now.Add(-s.settings.Hourly).Unix()), ByScore: true,
	}).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesUsageStore), err)
	}
	return pipeline(ctx, s.settings.Redis, len(idle), func(pipe goredis.Pipeliner, i int) {
		if parsed, ok := parseSeries(idle[i]); ok {
			pipe.SRem(ctx, imagedata.UsageRepositoryKey(parsed.repository), idle[i])
		}
		pipe.ZRem(ctx, imagedata.UsageIndexKey, idle[i])
		delete(s.known, idle[i])
	})
}

// changes names, for each container sampled in the closed hour, the series it ran last on another digest. A
// container that runs two digests at once is in a rollout: it has no previous version yet.
func (s *Sampler) changes(ids []string) []change {
	running, stored := map[slot][]string{}, map[slot][]string{}
	for id := range s.known {
		parsed, ok := parseSeries(id)
		if !ok {
			continue
		}
		key := slot{repository: parsed.repository, workload: parsed.workload, container: parsed.container}
		if _, live := slices.BinarySearch(ids, id); live {
			running[key] = append(running[key], id)
		} else {
			stored[key] = append(stored[key], id)
		}
	}
	out := make([]change, constants.DefaultInitValue, len(running))
	for key, live := range running {
		c := change{slot: key}
		if len(live) == constants.DefaultAddValue && len(stored[key]) > constants.DefaultInitValue {
			c.current = live[constants.DefaultInitValue]
			c.previous = slices.MaxFunc(stored[key], func(a, b string) int { return cmp.Or(cmp.Compare(s.known[a], s.known[b]), cmp.Compare(a, b)) })
		}
		out = append(out, c)
	}
	return out
}

// judgeChanges keeps, and returns for the health scores, one record per container whose changed versions compare before and after. Any other
// container's record is removed, so a rule never reads a verdict that no longer holds.
func (s *Sampler) judgeChanges(ctx context.Context, now time.Time, ids []string) ([]Comparison, error) {
	changes := s.changes(ids)
	hours := make([][]*goredis.MapStringStringCmd, len(changes))
	err := pipeline(ctx, s.settings.Redis, len(changes), func(pipe goredis.Pipeliner, i int) {
		if changes[i].previous != constants.EmptyString {
			hours[i] = []*goredis.MapStringStringCmd{
				pipe.HGetAll(ctx, imagedata.UsageHourlyKey(changes[i].previous)), pipe.HGetAll(ctx, imagedata.UsageHourlyKey(changes[i].current)),
			}
		}
	})
	if err != nil {
		return nil, err
	}
	kept := []Comparison{}
	return kept, pipeline(ctx, s.settings.Redis, len(changes), func(pipe goredis.Pipeliner, i int) {
		c := changes[i]
		key := imagedata.ComparisonKey(c.slot.workload.namespace, c.slot.workload.kind, c.slot.workload.name)
		record, ok := c.record(hours[i], now)
		if !ok {
			pipe.HDel(ctx, key, c.slot.container)
			return
		}
		kept = append(kept, record)
		// A record of plain strings and numbers always marshals.
		text, _ := json.Marshal(record)
		pipe.HSet(ctx, key, c.slot.container, string(text))
		pipe.Expire(ctx, key, s.settings.Hourly)
	})
}

func (c change) record(hours []*goredis.MapStringStringCmd, now time.Time) (Comparison, bool) {
	if hours == nil {
		return Comparison{}, false
	}
	tier, _, a, b := window(decodeAll(hours[constants.DefaultInitValue].Val()), decodeAll(hours[constants.DefaultAddValue].Val()))
	if tier != constants.UsageTierBeforeAfter || min(len(a), len(b)) < constants.UsageMinBuckets {
		return Comparison{}, false
	}
	from, _ := parseSeries(c.previous)
	to, _ := parseSeries(c.current)
	verdicts := judge(tier, a, b)
	return Comparison{
		Container: c.slot.container, Repository: c.slot.repository, From: from.digest, To: to.digest, At: now.Unix(),
		Memory: verdicts[constants.DefaultInitValue], Restarts: verdicts[constants.UsageHalf],
	}, true
}

func decodeAll(fields map[string]string) map[int64]Bucket {
	out := make(map[int64]Bucket, len(fields))
	for name, raw := range fields {
		at, err := strconv.ParseInt(name, constants.IntBase10, constants.IntBitSize64)
		if b, ok := DecodeBucket(raw); ok && err == nil {
			out[at] = b
		}
	}
	return out
}
