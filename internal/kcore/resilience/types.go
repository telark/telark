package resilience

import (
	"sync"
	"time"
)

type (
	CircuitBreakerState int
	CircuitBreaker      struct {
		state           CircuitBreakerState
		failureCount    int
		lastFailureTime time.Time
		mu              sync.RWMutex
		maxFailures     int
		timeout         time.Duration
		resetTimeout    time.Duration
	}

	CircuitBreakerError struct{}

	RateLimiter struct {
		interval time.Duration
		lastCall time.Time
		mu       sync.Mutex
	}

	Backoff struct {
		Steps    int
		Duration time.Duration
		Factor   float64
		Jitter   float64
		Cap      time.Duration
	}
)

const (
	Closed CircuitBreakerState = iota
	Open
	HalfOpen
)
