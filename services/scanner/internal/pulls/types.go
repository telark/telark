package pulls

import "sync"

type (
	// Broker passes pull tokens from the registry reader to the scan that waits for one. They stay in memory.
	Broker struct {
		mu      sync.Mutex
		waiting map[string]chan string
	}
)
