package rediscopy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
	rediscore "github.com/telark/telark/internal/x-ware/redis/core"
	"github.com/telark/telark/services/exporter/internal/constants"
)

var lg = constants.GetLogger(constants.PrefixCopyKeys)

// Run copies every key of the <source> server to the <target> server and returns the process's exit code.
func Run(ctx context.Context, addresses []string) int {
	if len(addresses) != constants.CopyKeysAddresses {
		lg.Error(string(constants.ErrCopyKeysUsage))
		return constants.ExitCodeFailure
	}
	source, target := addresses[constants.DefaultInitValue], addresses[constants.DefaultIncrementValue]
	copied, err := copyServer(ctx, source, target, os.Getenv(rediscore.EnvRedisPassword))
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrCopyKeysFailed), source, target, err))
		return constants.ExitCodeFailure
	}
	lg.Info(fmt.Sprintf(string(constants.InfCopyKeysCopied), copied, source, target))
	return constants.DefaultInitValue
}

// The target is emptied first, so a second run after a failed one starts clean.
func copyServer(ctx context.Context, source, target, password string) (int, error) {
	total := constants.DefaultInitValue
	for db := range constants.CopyKeysDatabases {
		from := redis.NewClient(&redis.Options{Addr: source, Password: password, DB: db})
		to := redis.NewClient(&redis.Options{Addr: target, DB: db})
		copied, err := copyDatabase(ctx, from, to)
		_, _ = from.Close(), to.Close()
		if err != nil {
			return total, fmt.Errorf(string(constants.ErrCopyKeysDatabase), db, err)
		}
		total += copied
	}
	return total, nil
}

func copyDatabase(ctx context.Context, from, to *redis.Client) (int, error) {
	if err := to.FlushDB(ctx).Err(); err != nil {
		return constants.DefaultInitValue, err
	}
	copied := constants.DefaultInitValue
	keys := from.Scan(ctx, constants.DefaultInitValue, constants.EmptyString, constants.CopyKeysScanCount).Iterator()
	for keys.Next(ctx) {
		found, err := copyKey(ctx, from, to, keys.Val())
		if err != nil {
			return copied, fmt.Errorf(string(constants.ErrCopyKeysKey), keys.Val(), err)
		}
		if found {
			copied++
		}
	}
	return copied, keys.Err()
}

// A key that expires during its copy is skipped: it has no type, reads back empty or has no TTL left. A type this
// copy doesn't know stops it.
func copyKey(ctx context.Context, from, to *redis.Client, key string) (bool, error) {
	kind, err := from.Type(ctx, key).Result()
	if err != nil {
		return false, err
	}
	switch kind {
	case constants.RedisTypeNone:
		return false, nil
	case constants.RedisTypeString:
		err = copyString(ctx, from, to, key)
	case constants.RedisTypeHash:
		err = copyHash(ctx, from, to, key)
	case constants.RedisTypeSet:
		err = copySet(ctx, from, to, key)
	case constants.RedisTypeSortedSet:
		err = copySortedSet(ctx, from, to, key)
	case constants.RedisTypeList:
		err = copyList(ctx, from, to, key)
	case constants.RedisTypeStream:
		err = copyStream(ctx, from, to, key)
	default:
		err = fmt.Errorf(string(constants.ErrCopyKeysType), kind)
	}
	if err != nil {
		return false, err
	}
	return copyExpiry(ctx, from, to, key)
}

// A key that expired since its type was read reads back nil, or empty, since Redis deletes a collection with its last member.
func copyString(ctx context.Context, from, to *redis.Client, key string) error {
	value, err := from.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return err
	}
	return to.Set(ctx, key, value, constants.DefaultInitValue).Err()
}

func copyHash(ctx context.Context, from, to *redis.Client, key string) error {
	fields, err := from.HGetAll(ctx, key).Result()
	if err != nil || len(fields) == constants.DefaultInitValue {
		return err
	}
	return to.HSet(ctx, key, fields).Err()
}

func copySet(ctx context.Context, from, to *redis.Client, key string) error {
	members, err := from.SMembers(ctx, key).Result()
	if err != nil || len(members) == constants.DefaultInitValue {
		return err
	}
	return to.SAdd(ctx, key, anySlice(members)...).Err()
}

func copySortedSet(ctx context.Context, from, to *redis.Client, key string) error {
	members, err := from.ZRangeWithScores(ctx, key, constants.DefaultInitValue, constants.RedisLastIndex).Result()
	if err != nil || len(members) == constants.DefaultInitValue {
		return err
	}
	return to.ZAdd(ctx, key, members...).Err()
}

func copyList(ctx context.Context, from, to *redis.Client, key string) error {
	items, err := from.LRange(ctx, key, constants.DefaultInitValue, constants.RedisLastIndex).Result()
	if err != nil || len(items) == constants.DefaultInitValue {
		return err
	}
	return to.RPush(ctx, key, anySlice(items)...).Err()
}

func anySlice(values []string) []any {
	converted := make([]any, len(values))
	for index, value := range values {
		converted[index] = value
	}
	return converted
}

// A key gone by now leaves the target too, where it would never expire. Zero time left expires it there at once.
func copyExpiry(ctx context.Context, from, to *redis.Client, key string) (bool, error) {
	left, err := from.PTTL(ctx, key).Result()
	switch {
	case err != nil:
		return false, err
	case left == constants.RedisNoExpiry:
		return true, nil
	case left == constants.RedisKeyGone:
		return false, to.Del(ctx, key).Err()
	}
	return true, to.PExpire(ctx, key, left).Err()
}

// Entries keep their IDs, and each group restarts before its oldest unacknowledged entry, so that one is delivered again.
func copyStream(ctx context.Context, from, to *redis.Client, key string) error {
	entries, err := from.XRange(ctx, key, constants.StreamRangeStart, constants.StreamRangeEnd).Result()
	if err != nil {
		return err
	}
	for index := range entries {
		if err := to.XAdd(ctx, &redis.XAddArgs{Stream: key, ID: entries[index].ID, Values: entries[index].Values}).Err(); err != nil {
			return err
		}
	}
	groups, err := from.XInfoGroups(ctx, key).Result()
	if err != nil {
		return err
	}
	for index := range groups {
		pending, err := from.XPending(ctx, key, groups[index].Name).Result()
		if err != nil {
			return err
		}
		start := groups[index].LastDeliveredID
		if pending.Count > constants.DefaultInitValue {
			start = previousID(pending.Lower)
		}
		if err := to.XGroupCreateMkStream(ctx, key, groups[index].Name, start).Err(); err != nil {
			return err
		}
	}
	return nil
}

// A stream ID is <milliseconds>-<sequence>, and a group that starts at an ID gets the entries after it.
func previousID(id string) string {
	milliseconds, sequence, _ := strings.Cut(id, constants.StreamIDSeparator)
	ms, _ := strconv.ParseUint(milliseconds, constants.DecimalBase, constants.BitSize64)
	seq, _ := strconv.ParseUint(sequence, constants.DecimalBase, constants.BitSize64)
	if seq > constants.DefaultInitValue {
		return fmt.Sprintf(constants.StreamIDFormat, ms, seq-constants.DefaultIncrementValue)
	}
	return fmt.Sprintf(constants.StreamIDFormat, ms-constants.DefaultIncrementValue, uint64(constants.StreamMaxSequence))
}
