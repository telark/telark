package publisher

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/services/discovery/internal/circuitbreaker"
	"github.com/telark/telark/services/discovery/internal/publisher"
)

const (
	signingKey    = "test-events-signing-key"
	failurePrefix = "failed to publish to stream apps:updates: "
	noRetries     = -1
	refusingAddr  = "127.0.0.1:1" // an IP: resolving a name would leave the synctest bubble
)

var (
	errRefused = errors.New("connection refused")
	event      = application.UpdateEvent{Name: "app-1", Spec: map[string]any{"name": "app-1"}}
)

// The retries wait minutes in all, which synctest's clock skips.
func TestPublishUpdateGivesUpWithTheCause(t *testing.T) {
	t.Setenv(dataconstants.EnvEventsSigningKey, signingKey)
	circuitbreaker.GetManager().Reset(circuitbreaker.DependencyRedis)
	t.Cleanup(func() { circuitbreaker.GetManager().Reset(circuitbreaker.DependencyRedis) })
	synctest.Test(t, func(t *testing.T) {
		rdb := redis.NewClient(&redis.Options{
			Addr:       refusingAddr,
			MaxRetries: noRetries,
			Dialer:     func(context.Context, string, string) (net.Conn, error) { return nil, errRefused },
		})
		defer func() { _ = rdb.Close() }()
		err := publisher.PublishUpdate(t.Context(), rdb, event)
		if !errors.Is(err, errRefused) || !strings.HasPrefix(err.Error(), failurePrefix+"gave up after 10 attempts: ") {
			t.Errorf("PublishUpdate = %v, want it to name the attempts and wrap %v", err, errRefused)
		}
	})
}

// Neither failure can heal, so neither reaches Redis: a nil client would panic.
func TestPublishUpdateRefusesWhatItCannotSign(t *testing.T) {
	cases := map[string]struct {
		key   string
		event application.UpdateEvent
		want  string
	}{
		"no signing key": {event: event, want: "no TELARK_EVENTS_SIGNING_KEY to sign the application update with"},
		"no JSON encoding": {
			key: signingKey, event: application.UpdateEvent{Spec: map[string]any{"bad": func() {}}}, want: "failed to marshal payload: ",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(dataconstants.EnvEventsSigningKey, c.key)
			err := publisher.PublishUpdate(t.Context(), nil, c.event)
			if err == nil || !strings.HasPrefix(err.Error(), failurePrefix+c.want) {
				t.Errorf("PublishUpdate = %v, want %q", err, failurePrefix+c.want)
			}
		})
	}
}
