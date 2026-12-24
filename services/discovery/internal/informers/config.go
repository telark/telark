package informers

import (
	"context"

	"github.com/redis/go-redis/v9"
	applicationmodel "github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
)

// Recording is as whom, with which keys and to where the informers record what they see; nil means they don't.
type Recording struct {
	Replica     string
	SigningKey  string
	HashKeyDir  string
	ValueKeyDir string
	ValuesOff   bool
	Hiding      *releases.Hiding
	To          recorder.Sender
}

type Config struct {
	RDB          *redis.Client
	LeaderFn     func(context.Context) bool
	ReplicaID    string
	DiscoverApps func(context.Context, *redis.Client) ([]applicationmodel.Application, error)
	RunPrewarmNS func(context.Context, *redis.Client, string) error
	Releases     *Recording
}
