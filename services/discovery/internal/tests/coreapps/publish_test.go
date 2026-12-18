package coreapps

import (
	"testing"
	"testing/synctest"
	"time"

	goredis "github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/applications/core"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

// Without a signing key every publish fails before it reaches Redis: the app is marked failed
// once the attempts and the waits between them are spent.
func TestPublishGivesUpAfterItsAttempts(t *testing.T) {
	t.Setenv(dataconstants.EnvEventsSigningKey, constants.EmptyString)
	// Built outside the bubble: NewClient resolves localhost, which synctest refuses.
	rdb := goredis.NewClient(&goredis.Options{})
	defer func() { _ = rdb.Close() }()
	synctest.Test(t, func(t *testing.T) {
		apps := []application.Application{{Name: "shop"}}
		start := time.Now()
		core.PublishApplications(t.Context(), rdb, apps, nil)
		testutil.Equal(t, "failed", core.IsPublishFailed(&apps[constants.DefaultInitValue]), true)
		testutil.Equal(t, "wait between attempts", time.Since(start),
			(constants.SnapshotWriteMaxAttempts-constants.DefaultAddValue)*constants.SnapshotWriteRetryIntervalSec*time.Second)
	})
}
