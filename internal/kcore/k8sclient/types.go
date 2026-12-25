package k8sclient

import (
	"sync"
	"time"
)

type (
	// Each service tunes its own limit, so the variable names differ while the
	// reading does not.
	RateLimitEnv struct {
		QPSVar       string
		BurstVar     string
		DefaultQPS   float64
		DefaultBurst int
	}

	reachabilityState struct {
		mu        sync.Mutex
		checkedAt time.Time
		healthy   bool
	}
)
