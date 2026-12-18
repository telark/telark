package coordination

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/coordination"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const renewPeriods = 3

// Fails every command before it dials, so a loop runs on the fake clock alone.
type downRedis struct{ commands *atomic.Int64 }

func (downRedis) DialHook(next redis.DialHook) redis.DialHook { return next }

func (d downRedis) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		d.commands.Add(constants.DefaultAddValue)
		err := errors.New("valkey is down")
		cmd.SetErr(err)
		return err
	}
}

func (downRedis) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

// A loop that runs for a few renew periods asks for the election once per period.
func TestElectionLoopsAskEveryRenewPeriod(t *testing.T) {
	cases := map[string]struct {
		run    func(context.Context, *coordination.CoordinationBundle, *redis.Client)
		atOnce int64
	}{
		"prewarm, which also campaigns at once": {
			run: func(ctx context.Context, b *coordination.CoordinationBundle, rdb *redis.Client) {
				coordination.RunPrewarmLeaderLoop(ctx, b, "replica-1", rdb)
			},
			atOnce: constants.DefaultAddValue,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// Built outside the bubble: NewClient resolves localhost, which synctest refuses.
			commands := new(atomic.Int64)
			rdb := redis.NewClient(&redis.Options{})
			rdb.AddHook(downRedis{commands: commands})
			defer func() { _ = rdb.Close() }()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), renewPeriods*constants.CoordinationElectionRenew+time.Second)
				defer cancel()
				tc.run(ctx, coordination.NewCoordinationBundle(rdb, "replica-1"), rdb)
				testutil.Equal(t, "election commands", commands.Load(), tc.atOnce+renewPeriods)
			})
		})
	}
}
