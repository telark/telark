package rediscopy

import (
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/redis/go-redis/v9"
	rediscore "github.com/telark/telark/internal/x-ware/redis/core"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/rediscopy"
)

const (
	password    = "source-password"
	authDB      = 1
	stringKey   = "analyzer:shop:cart"
	stringValue = "{\"insights\":[]}\x00binary"
	expiringKey = "auth:passkey:invite:abc"
	expiry      = time.Hour
	hashKey     = "notif:item:1"
	setKey      = "auth:passkey:enroll-tokens-of:release_lead"
	sortedKey   = "analyzer:index"
	listKey     = "exporter:list"
	streamKey   = "notif:events"
	emptyStream = "insights:jobs"
	staleKey    = "left:by:a:failed:run"
	unknownKey  = "hyperloglog"
	field       = "event"
	group       = "webhook:ops"
	idleGroup   = "analyzer"
	consumer    = "notifier-1"
	streamStart = "0"
	noType      = "none"
	firstID     = "5-0"
	secondID    = "5-1"
	thirdID     = "6-0"
	fourthID    = "7-0"
	failure     = "ERR injected"
	unreachable = "127.0.0.1:1"
	lowestID    = "0-1"
	newEntries  = ">"
	typeCommand = "TYPE"
	readCount   = 10
	delivered   = 3
	runs        = 2
	first       = 0
	second      = 1
	last        = 3
	one         = 1
	two         = 2
	three       = 3
	four        = 4
	noTTL       = 0
	lowScore    = 1
	highScore   = 2
	everything  = -1
	rangeStart  = "-"
	rangeEnd    = "+"
	separator   = " "
	succeeded   = constants.DefaultInitValue
)

func seeded(t *testing.T) (source, target *miniredis.Miniredis) {
	t.Helper()
	source, target = miniredis.RunT(t), miniredis.RunT(t)
	source.RequireAuth(password)
	t.Setenv(rediscore.EnvRedisPassword, password)
	ctx := t.Context()
	rdb := redis.NewClient(&redis.Options{Addr: source.Addr(), Password: password})
	t.Cleanup(func() { _ = rdb.Close() })
	for _, id := range []string{firstID, secondID, thirdID, fourthID} {
		rdb.XAdd(ctx, &redis.XAddArgs{Stream: streamKey, ID: id, Values: map[string]any{field: id}})
	}
	// The group read three entries and acknowledged only the first, so the second is its oldest pending one.
	rdb.XGroupCreate(ctx, streamKey, group, streamStart)
	rdb.XReadGroup(ctx, &redis.XReadGroupArgs{Group: group, Consumer: consumer, Streams: []string{streamKey, newEntries}, Count: delivered})
	rdb.XAck(ctx, streamKey, group, firstID)
	rdb.XGroupCreateMkStream(ctx, emptyStream, idleGroup, thirdID)
	rdb.Set(ctx, stringKey, stringValue, constants.DefaultInitValue)
	rdb.HSet(ctx, hashKey, field, stringValue)
	rdb.SAdd(ctx, setKey, firstID, secondID)
	rdb.ZAdd(ctx, sortedKey, redis.Z{Score: highScore, Member: secondID}, redis.Z{Score: lowScore, Member: firstID})
	rdb.RPush(ctx, listKey, firstID, secondID, firstID)
	seed(t, source.DB(authDB).Set(expiringKey, stringValue))
	source.DB(authDB).SetTTL(expiringKey, expiry)
	seed(t, target.Set(staleKey, stringValue))
	return source, target
}

func run(t *testing.T, source, target *miniredis.Miniredis, want int) {
	t.Helper()
	if code := rediscopy.Run(t.Context(), []string{source.Addr(), target.Addr()}); code != want {
		t.Fatalf("Run = %d, want %d", code, want)
	}
}

func seed(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func client(t *testing.T, from *miniredis.Miniredis) *redis.Client {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: from.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

func readGroup(t *testing.T, rdb *redis.Client) []redis.XMessage {
	t.Helper()
	read, err := rdb.XReadGroup(t.Context(), &redis.XReadGroupArgs{
		Group: group, Consumer: consumer, Streams: []string{streamKey, newEntries}, Count: readCount}).Result()
	if err != nil {
		t.Fatalf("group read: %v", err)
	}
	return read[first].Messages
}

func TestRun_CopiesEveryType(t *testing.T) {
	source, target := seeded(t)
	// A second run must leave the same keys: the first one's are flushed, not added to.
	for range runs {
		run(t, source, target, succeeded)
	}
	if target.Exists(staleKey) {
		t.Error("the target kept a key the source doesn't hold")
	}
	if got, _ := target.Get(stringKey); got != stringValue {
		t.Errorf("string = %q, want %q", got, stringValue)
	}
	if got := target.HGet(hashKey, field); got != stringValue {
		t.Errorf("hash field = %q, want %q", got, stringValue)
	}
	if members, _ := target.SMembers(setKey); len(members) != two {
		t.Errorf("set members = %v, want %d", members, two)
	}
	if items, _ := target.List(listKey); strings.Join(items, separator) != strings.Join([]string{firstID, secondID, firstID}, separator) {
		t.Errorf("list = %v, want the source's order", items)
	}
	ranked, _ := client(t, target).ZRangeWithScores(t.Context(), sortedKey, first, everything).Result()
	if len(ranked) != two || ranked[first].Member != firstID || ranked[second].Score != highScore {
		t.Errorf("sorted set = %v, want %s then %s with their scores", ranked, firstID, secondID)
	}
}

func TestRun_CopiesExpiryAndDatabases(t *testing.T) {
	source, target := seeded(t)
	run(t, source, target, succeeded)
	if got, _ := target.DB(authDB).Get(expiringKey); got != stringValue {
		t.Errorf("database %d string = %q, want %q", authDB, got, stringValue)
	}
	if left := target.DB(authDB).TTL(expiringKey); left <= noTTL || left > expiry {
		t.Errorf("TTL = %v, want up to %v", left, expiry)
	}
	if left := target.TTL(stringKey); left != noTTL {
		t.Errorf("TTL of a key without one = %v", left)
	}
}

func TestRun_CopiesStreamsWithTheirGroups(t *testing.T) {
	source, target := seeded(t)
	run(t, source, target, succeeded)
	rdb := client(t, target)
	entries, _ := rdb.XRange(t.Context(), streamKey, rangeStart, rangeEnd).Result()
	if len(entries) != four || entries[first].ID != firstID || entries[last].ID != fourthID || entries[second].Values[field] != secondID {
		t.Fatalf("stream entries = %v, want the source's four with their IDs", entries)
	}
	// Delivered again from the oldest unacknowledged entry on, the acknowledged one before it left out.
	if messages := readGroup(t, rdb); len(messages) != three || messages[first].ID != secondID {
		t.Fatalf("group read = %v, want the three entries from %s", messages, secondID)
	}
	groups, err := rdb.XInfoGroups(t.Context(), emptyStream).Result()
	if err != nil || len(groups) != one || groups[first].Name != idleGroup || groups[first].LastDeliveredID != thirdID {
		t.Fatalf("groups of the empty stream = %v (%v), want %s at %s", groups, err, idleGroup, thirdID)
	}
}

func TestRun_GroupRestartsBeforeTheOldestPendingEntry(t *testing.T) {
	cases := map[string]struct {
		pending string
		ids     []string
		want    int
	}{
		"a sequence above zero":    {pending: secondID, ids: []string{firstID, secondID}, want: one},
		"the first of its instant": {pending: thirdID, ids: []string{firstID, thirdID}, want: one},
		"the lowest ID":            {pending: lowestID, ids: []string{lowestID, firstID}, want: two},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			source, target := miniredis.RunT(t), miniredis.RunT(t)
			t.Setenv(rediscore.EnvRedisPassword, constants.EmptyString)
			ctx := t.Context()
			rdb := client(t, source)
			for _, id := range c.ids {
				rdb.XAdd(ctx, &redis.XAddArgs{Stream: streamKey, ID: id, Values: map[string]any{field: id}})
			}
			rdb.XGroupCreate(ctx, streamKey, group, streamStart)
			readGroup(t, rdb)
			for _, id := range c.ids {
				if id != c.pending {
					rdb.XAck(ctx, streamKey, group, id)
				}
			}
			run(t, source, target, succeeded)
			if messages := readGroup(t, client(t, target)); len(messages) != c.want || messages[first].ID != c.pending {
				t.Fatalf("group read = %v, want %d entries from %s", messages, c.want, c.pending)
			}
		})
	}
}

func TestRun_Usage(t *testing.T) {
	for _, addresses := range [][]string{nil, {unreachable}, {unreachable, unreachable, unreachable}} {
		if code := rediscopy.Run(t.Context(), addresses); code != constants.ExitCodeFailure {
			t.Errorf("Run(%v) = %d, want %d", addresses, code, constants.ExitCodeFailure)
		}
	}
}

func TestRun_StopsOnATypeItDoesNotKnow(t *testing.T) {
	source, target := seeded(t)
	_, err := source.PfAdd(unknownKey, field)
	seed(t, err)
	run(t, source, target, constants.ExitCodeFailure)
}

func TestRun_StopsOnAWrongPassword(t *testing.T) {
	source, target := seeded(t)
	t.Setenv(rediscore.EnvRedisPassword, failure)
	run(t, source, target, constants.ExitCodeFailure)
}

func answer(broken *miniredis.Miniredis, command string, reply func(*server.Peer)) {
	broken.Server().SetPreHook(func(peer *server.Peer, name string, _ ...string) bool {
		if !strings.EqualFold(name, command) {
			return false
		}
		reply(peer)
		return true
	})
}

func TestRun_SkipsAKeyGoneSinceTheScan(t *testing.T) {
	source, target := seeded(t)
	answer(source, typeCommand, func(peer *server.Peer) { peer.WriteInline(noType) })
	run(t, source, target, succeeded)
	if keys := target.Keys(); len(keys) != constants.DefaultInitValue {
		t.Fatalf("copied %v, want nothing", keys)
	}
}

// The services are stopped but TTLs keep running: a key that expires during its copy must not land without its expiry.
func TestRun_DropsAKeyThatExpiresDuringItsCopy(t *testing.T) {
	cases := map[string]func(*miniredis.Miniredis) error{
		"GET":      func(m *miniredis.Miniredis) error { return m.Set(stringKey, stringValue) },
		"PTTL":     func(m *miniredis.Miniredis) error { return m.Set(stringKey, stringValue) },
		"HGETALL":  func(m *miniredis.Miniredis) error { m.HSet(stringKey, field, stringValue); return nil },
		"SMEMBERS": func(m *miniredis.Miniredis) error { _, err := m.SAdd(stringKey, firstID); return err },
		"ZRANGE":   func(m *miniredis.Miniredis) error { _, err := m.ZAdd(stringKey, lowScore, firstID); return err },
		"LRANGE":   func(m *miniredis.Miniredis) error { _, err := m.Push(stringKey, firstID); return err },
	}
	for command, add := range cases {
		t.Run(command, func(t *testing.T) {
			source, target := miniredis.RunT(t), miniredis.RunT(t)
			t.Setenv(rediscore.EnvRedisPassword, constants.EmptyString)
			seed(t, add(source))
			source.SetTTL(stringKey, expiry)
			source.Server().SetPreHook(func(_ *server.Peer, name string, _ ...string) bool {
				if strings.EqualFold(name, command) {
					source.FastForward(expiry)
				}
				return false
			})
			run(t, source, target, succeeded)
			if keys := target.Keys(); len(keys) != constants.DefaultInitValue {
				t.Fatalf("copied %v, want nothing", keys)
			}
		})
	}
}

func TestRun_StopsOnACommandThatFails(t *testing.T) {
	sourceCommands := []string{"SCAN", typeCommand, "GET", "HGETALL", "SMEMBERS", "ZRANGE", "LRANGE", "XRANGE", "XINFO", "XPENDING", "PTTL"}
	targetCommands := []string{"FLUSHDB", "SET", "HSET", "SADD", "ZADD", "RPUSH", "XADD", "XGROUP", "PEXPIRE"}
	for index, command := range append(sourceCommands, targetCommands...) {
		t.Run(command, func(t *testing.T) {
			source, target := seeded(t)
			broken := source
			if index >= len(sourceCommands) {
				broken = target
			}
			answer(broken, command, func(peer *server.Peer) { peer.WriteError(failure) })
			run(t, source, target, constants.ExitCodeFailure)
		})
	}
}
