package recorder

import "time"

const (
	noResource   = ""
	none         = 0
	readySlot    = 1
	sendBatch    = 100
	sendBytes    = 1 << 20
	recoverShare = 4
	retryDelay   = 2 * time.Second
	anyID        = "*"
	logPrefix    = "ReleaseRecorder: "
	logRefused   = "The %s record of %q in namespace %q was not sent, and the release history has a gap: %v"
)

// The API server folds old managers into this entry, which then looks new without having written anything.
const foldedManager = "ancient-changes"
