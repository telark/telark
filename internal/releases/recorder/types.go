package recorder

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	kinformers "github.com/telark/telark/internal/kcore/informers"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type Options struct {
	Producer       string
	SigningKey     string
	FingerprintKey []byte
	// Started separates a namespace created under watch from one that was there before this process.
	Started time.Time
	Apps    func(namespace string, obj *unstructured.Unstructured) []string
	Created func(namespace string) time.Time
}

// Sender takes signed records in order, all of them or none.
type Sender interface {
	Send(ctx context.Context, entries []string) error
}

type Recorder struct {
	opts    Options
	mu      sync.Mutex
	seq     uint64
	streams map[kinformers.Stream]*stream
	queue   []string
	bytes   int
	lost    loss
	ready   chan struct{}
}

type stream struct {
	objects map[string]*object
	version string
	through time.Time
	told    time.Time
}

type object struct {
	last *unstructured.Unstructured
	apps []string
}

type loss struct {
	count   uint64
	since   time.Time
	streams map[kinformers.Stream]struct{}
}

type Valkey struct {
	client *redis.Client
}
