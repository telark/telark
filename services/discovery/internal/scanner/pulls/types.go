package pulls

import "sync"

type (
	// Broker passes pull tokens from the registry reader to the scans that wait for one. They stay in memory.
	Broker struct {
		mu      sync.Mutex
		waiting map[string][]chan string
	}
)
