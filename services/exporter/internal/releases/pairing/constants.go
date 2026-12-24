package pairing

import "time"

const (
	none = 0
	one  = 1

	noText    = ""
	noVersion = "0"

	digitBase = 4
	decimal   = 10
	uintBits  = 64

	rowVersion = "@"
	rowDeleted = "deleted"
	rowAudit   = "audit:"
	slash      = "/"
	lineBreak  = "\n"

	digestBytes = 16

	maxNamed   = 10
	maxOptions = 256
	maxBroken  = 64

	indexFormat = 1

	hour        = time.Hour
	retainHours = 4
)

// The default timings: Wait covers the API server's webhook retries, Lag a slow watch, Skew the clocks of two nodes.
const (
	DefaultWait    = 5 * time.Minute
	DefaultSilence = 5 * time.Minute
	DefaultLag     = time.Minute
	DefaultSkew    = 2 * time.Second
	DefaultKeep    = 10 * time.Minute
	DefaultStale   = 10 * time.Minute
	DefaultMaxKeys = 500_000
)
