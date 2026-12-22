package values

import (
	"errors"
	"time"
)

const (
	none       = 0
	one        = 1
	oneDay     = 24 * time.Hour
	lockFile   = "LOCK"
	dayLayout  = "2006-01-02"
	extension  = ".jsonl"
	keyBytes   = 16
	readBuffer = 64 << 10
	sumFormat  = "%08x "
	sumBytes   = 9
	newline    = '\n'
	blank      = " "
	noData     = ""
)

var (
	ErrClosed = errors.New("the value store is closed")

	errLine = errors.New("the line does not match its checksum")
)
