package publisher

import (
	"errors"
	"testing"
	"testing/synctest"

	natssrvtest "github.com/nats-io/nats-server/v2/test"
	"github.com/nats-io/nats.go"
	resourceshared "github.com/telark/telark/internal/data/resources/shared"
	natscore "github.com/telark/telark/internal/x-ware/nats/core"
	"github.com/telark/telark/services/discovery/internal/circuitbreaker"
	"github.com/telark/telark/services/discovery/internal/publisher"
)

// Asks the embedded NATS server for an ephemeral port.
const randomPort = -1

const failurePrefix = "failed to publish to topic telark.applications.update: gave up after 10 attempts: "

var params = publisher.PublishUpdateParams{
	Name:    "app-1",
	Scope:   resourceshared.ApplicationSpecScope,
	Group:   natscore.Applications,
	Data:    map[string]any{"name": "app-1"},
	ResType: resourceshared.Application,
}

// The retries wait minutes in all, which synctest's clock skips. Each publish fails
// before it reaches the network, since a bubble can't wait on another goroutine's I/O.
func TestPublishUpdateFailureNamesTopicAttemptsAndCause(t *testing.T) {
	cases := map[string]struct {
		client *natscore.NATSClient
		want   string
		cause  error
	}{
		"no client": {
			want: failurePrefix + "nats client not connected",
		},
		"a JetStream context whose connection closed": {
			client: staleJetStream(t),
			want:   failurePrefix + nats.ErrConnectionClosed.Error(),
			cause:  nats.ErrConnectionClosed,
		},
		"a publish that returns neither an ack nor an error": {
			client: acklessJetStream(t),
			want:   failurePrefix + nats.ErrInvalidJSAck.Error(),
			cause:  nats.ErrInvalidJSAck,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			circuitbreaker.GetManager().Reset(circuitbreaker.DependencyNATS)
			synctest.Test(t, func(t *testing.T) {
				err := publisher.PublishUpdate(params, tc.client)
				if err == nil || err.Error() != tc.want {
					t.Fatalf("PublishUpdate = %v, want %q", err, tc.want)
				}
				if tc.cause != nil && !errors.Is(err, tc.cause) {
					t.Errorf("PublishUpdate = %v, want it to wrap %v", err, tc.cause)
				}
			})
		})
	}
}

func staleJetStream(t *testing.T) *natscore.NATSClient {
	t.Helper()
	url := serverURL(t)
	conn := connect(t, url)
	closed := connect(t, url)
	js, err := closed.JetStream()
	if err != nil {
		t.Fatalf("jetstream: %v", err)
	}
	closed.Close()
	return &natscore.NATSClient{Conn: conn, JetStream: js}
}

type acklessContext struct{ nats.JetStreamContext }

func (acklessContext) Publish(string, []byte, ...nats.PubOpt) (*nats.PubAck, error) {
	return nil, nil
}

func acklessJetStream(t *testing.T) *natscore.NATSClient {
	t.Helper()
	return &natscore.NATSClient{Conn: connect(t, serverURL(t)), JetStream: acklessContext{}}
}

func serverURL(t *testing.T) string {
	t.Helper()
	opts := natssrvtest.DefaultTestOptions
	opts.Port = randomPort
	srv := natssrvtest.RunServer(&opts)
	t.Cleanup(srv.Shutdown)
	return srv.ClientURL()
}

func connect(t *testing.T, url string) *nats.Conn {
	t.Helper()
	conn, err := nats.Connect(url)
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	t.Cleanup(conn.Close)
	return conn
}
