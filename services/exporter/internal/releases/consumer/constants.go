package consumer

import (
	"errors"
	"time"
)

const (
	none = 0
	one  = 1

	noText = ""

	pollInterval  = 2 * time.Second
	saveInterval  = 30 * time.Second
	epochInterval = 30 * time.Second
	indexInterval = time.Hour
	// Pairing late events reads the whole ledger, so they are gathered first.
	lateInterval = 10 * time.Minute
	lateEvents   = 10_000

	retryDelay    = time.Second
	maxRetryDelay = 30 * time.Second
	retryGrowth   = 2

	streamPage  = 256
	cycleEvents = 10_000
	streamStart = "-"
	streamEnd   = "+"

	journalFile         = "journal"
	defaultJournalBytes = 32 << 20
	dropShare           = 4
	space               = " "
	newline             = '\n'

	wrapFormat = "%w: %w"

	logPrefix  = "Releases: "
	logRefused = "refused %d release records that were unsigned or malformed"
	logValkey  = "the release stream cannot be used, trying again in %s: %s"
	logFull    = "the ledger cannot be written, trying again: %s"
	logIndex   = "the pairing index was not saved: %s"
	logDropped = "the pairing journal is over its limit: dropped its oldest %d writes and %d events"
	logPrune   = "the ledger was not pruned: %s"
	logForeign = "%d release records have another version of the stream contract than %d: each one leaves a gap"
	logTaken   = "the periods without values are in the ledger, but the key volume cannot be told: %s"
	logCut     = "the pairing journal ended in a frame that was never acknowledged: dropped %d bytes"
)

var (
	ErrStopped = errors.New("the release consumer has stopped")
	ErrMarkers = errors.New("an erase needs markers, and each one a resource and the name of an object")
	// ErrUnfinished means that a repeated erase is not needed.
	ErrUnfinished = errors.New("the erase is recorded but not finished, and goes on by itself")
)
