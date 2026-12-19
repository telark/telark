package resilience

import (
	"time"
)

func NewRateLimiter(interval time.Duration) *RateLimiter {
	return &RateLimiter{
		interval: interval,
		lastCall: time.Time{},
	}
}

func (rl *RateLimiter) Wait() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	timeSinceLastCall := now.Sub(rl.lastCall)

	if timeSinceLastCall < rl.interval {
		sleepTime := rl.interval - timeSinceLastCall
		time.Sleep(sleepTime)
	}

	rl.lastCall = time.Now()
}
