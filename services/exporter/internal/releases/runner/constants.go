package runner

import "time"

const (
	valuesDir  = "values"
	pairingDir = "pairing"
	keysDir    = "keys"

	// A full disk never costs the newest week.
	historyFloor = 7 * 24 * time.Hour

	lockDelay    = 2 * time.Second
	retryDelay   = time.Second
	retryGrowth  = 2
	maxRetry     = 5 * time.Minute
	listenerStop = 5 * time.Second

	network = "tcp"

	StateStarting  = "starting"
	StateWaiting   = "waiting-for-lock"
	StateRunning   = "running"
	StateFailed    = "failed"
	StateStopped   = "stopped"
	StateListening = "listening"

	partRecorder = "the release recorder"
	partListener = "the audit listener"

	logPrefix = "Releases: "
	logState  = "%s is %s"
	logCause  = "%s is %s: %s"
	logTrace  = "panic: %v\n%s"
	errPanic  = "panic: %v"
)
