package queues

import (
	"context"
	"sync"
)

// The zero value is ready: one per process, so a restart of the main service starts no second pair of loops.
type Consumers struct {
	once   sync.Once
	cancel context.CancelFunc
	loops  sync.WaitGroup
}
