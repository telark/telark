package ledger

import (
	"errors"
	"math"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

const (
	defaultSegmentBytes = 32 << 20
	reserveBytes        = 1 << 20
	readBuffer          = 64 << 10
	maxOffset           = math.MaxInt64

	none      = 0
	one       = 1
	oneDay    = 24 * time.Hour
	oldest    = 0
	firstSeq  = 1
	emptyHash = ""
	noReason  = ""

	headFile    = "HEAD"
	lockFile    = "LOCK"
	segmentsDir = "segments"
	dayLayout   = "2006/01/2006-01-02"

	extPlain    = ".jsonl"
	extGzip     = ".jsonl.gz"
	extManifest = ".manifest.json"

	dot       = "."
	space     = " "
	newline   = '\n'
	decimal   = 10
	indexBits = 31

	wrapFormat    = "%w: %w"
	segmentFormat = "%w: segment %s: %w"
)

var (
	ErrLocked      = durable.ErrLocked
	ErrClosed      = errors.New("the ledger is closed")
	ErrStopped     = errors.New("the ledger stopped after a failed append it could not undo")
	ErrOtherWriter = errors.New("HEAD was changed by another writer")
	ErrFull        = errors.New("the ledger reached its size limit and has nothing left to prune")
	ErrHead        = errors.New("HEAD does not match the segments")
	ErrBroken      = errors.New("the ledger chain is broken")

	errTorn       = errors.New("the last line is incomplete")
	errFormat     = errors.New("the line is not a hash and an entry")
	errHash       = errors.New("the hash does not match the line")
	errSeq        = errors.New("the sequence number is not the next one")
	errShort      = errors.New("the segment holds fewer entries than recorded")
	errFiles      = errors.New("its files are incomplete or unexpected")
	errManifest   = errors.New("the manifest does not match the segment")
	errLink       = errors.New("it does not follow the segment before it")
	errOldest     = errors.New("older entries are missing and no prune entry covers them")
	errEnd        = errors.New("the last entry is not the one in HEAD")
	errSize       = errors.New("the open segment has an unexpected size")
	errPastTarget = errors.New("past the last wanted entry")
)
