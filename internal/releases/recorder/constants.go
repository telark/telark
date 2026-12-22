package recorder

import "time"

const (
	noResource   = ""
	none         = 0
	readySlot    = 1
	sendBatch    = 100
	recoverShare = 4
	retryDelay   = 2 * time.Second
	anyID        = "*"
)

// The API server folds old managers into this entry, which then looks new without having written anything.
const foldedManager = "ancient-changes"
