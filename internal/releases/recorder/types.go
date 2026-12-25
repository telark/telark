package recorder

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type Options struct {
	Producer   string
	SigningKey string
	ValuesOff  bool
	Hiding     *releases.Hiding
	// Started separates a namespace created under watch from one that was there before this process.
	Started time.Time
	Apps    func(obj *unstructured.Unstructured) []string
	Created func(namespace string) time.Time
}

// Sender takes signed records in order, all of them or none, and gives the epoch the exporter published.
type Sender interface {
	Send(ctx context.Context, entries []string) error
	Epoch(ctx context.Context) (string, error)
}

type Recorder struct {
	opts    Options
	mu      sync.Mutex
	seq     uint64
	streams map[kinformers.Stream]*stream
	// scope and policies are what was last said, to say again after a loss.
	scope    *releases.Scope
	policies map[string]releases.Policy
	closed   map[string]time.Time
	queue    []string
	bytes    int
	lost     loss
	ready    chan struct{}
	keys     installed
	// epoch is the highest one read, and epochSeen when. A stream takes it once a bookmark proves it caught up.
	epoch     uint64
	epochSeen time.Time
}

// installed has no id while no hashing key is there: a key made by this process then hashes for its records alone.
type installed struct {
	id     string
	hash   []byte
	values *releases.Keys
}

// Watch is one namespace's informers: a list they still had under way when it stopped opens nothing.
type Watch struct {
	*Recorder

	namespace string
	mu        sync.RWMutex
	stopped   bool
}

type stream struct {
	objects map[string]*object
	version string
	created time.Time
	through time.Time
	told    time.Time
	epoch   uint64
}

type object struct {
	last  *unstructured.Unstructured
	apps  []string
	print string
	// keyID is the hashing key of print.
	keyID string
}

type loss struct {
	count   uint64
	since   time.Time
	streams map[kinformers.Stream]opening
}

type opening struct {
	reason string
	since  time.Time
}

type Valkey struct {
	client *redis.Client
}
