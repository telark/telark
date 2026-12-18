package coreapps

import (
	"encoding/json"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/application"
	datashared "github.com/telark/telark/internal/data/shared"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/applications/core"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const signingKey = "test-events-signing-key"

// One Published entry per application, flipped in place rather than appended.
func TestPublishedCondition(t *testing.T) {
	app := &application.Application{}
	testutil.Equal(t, "no condition yet", core.PublishedCondition(app) == nil, true)
	testutil.Equal(t, "not published", core.IsPublished(app), false)
	testutil.Equal(t, "not failed", core.IsPublishFailed(app), false)

	core.MarkPublishFailed(app)
	testutil.Equal(t, "failed", core.IsPublishFailed(app), true)
	testutil.Equal(t, "failed status", core.PublishedCondition(app).Status, datashared.ConditionFalse)
	testutil.Equal(t, "failed reason", core.PublishedCondition(app).Reason, application.ConditionReasonFailed)

	core.MarkPublished(app)
	testutil.Equal(t, "one condition", len(app.Conditions), constants.DefaultAddValue)
	testutil.Equal(t, "published", core.IsPublished(app), true)
	testutil.Equal(t, "no longer failed", core.IsPublishFailed(app), false)
	testutil.Equal(t, "type", app.Conditions[constants.DefaultInitValue].Type, application.ConditionTypePublished)
	testutil.Equal(t, "created reason", app.Conditions[constants.DefaultInitValue].Reason, application.ConditionReasonCreated)
}

// The payload was built before MarkPublished, so no CR ever carried the condition and the
// UI Published row never rendered; the app itself reads published only once the publish landed.
func TestPublishedPayloadCarriesCondition(t *testing.T) {
	t.Setenv(dataconstants.EnvEventsSigningKey, signingKey)
	rdb := goredis.NewClient(&goredis.Options{Addr: testutil.RedisEnv(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	apps := []application.Application{{Name: "shop"}}
	core.PublishApplications(t.Context(), nil, apps, nil)
	testutil.Equal(t, "nothing published without a client", core.IsPublished(&apps[constants.DefaultInitValue]), false)
	core.PublishApplications(t.Context(), rdb, apps, nil)

	entries, err := rdb.XRange(t.Context(), application.UpdatesStream, "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "one entry", len(entries), constants.DefaultAddValue)
	raw, ok := entries[constants.DefaultInitValue].Values[application.UpdateField].(string)
	testutil.Equal(t, "entry is a string", ok, true)
	signed, ok := xauthz.VerifyRedisEntry(signingKey, application.UpdatesStream, raw)
	testutil.Equal(t, "entry verifies", ok, true)
	var published application.UpdateEvent
	if err := json.Unmarshal([]byte(signed), &published); err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "name", published.Name, "shop")
	payload := published.Spec
	conditions, ok := payload["conditions"].([]any)
	testutil.Equal(t, "payload has conditions", ok, true)
	testutil.Equal(t, "one condition", len(conditions), constants.DefaultAddValue)
	condition, ok := conditions[constants.DefaultInitValue].(map[string]any)
	testutil.Equal(t, "condition is an object", ok, true)
	testutil.Equal(t, "type", condition["type"], any(application.ConditionTypePublished))
	testutil.Equal(t, "status", condition["status"], any(string(datashared.ConditionTrue)))
	testutil.Equal(t, "app published once the publish landed", core.IsPublished(&apps[constants.DefaultInitValue]), true)
}
