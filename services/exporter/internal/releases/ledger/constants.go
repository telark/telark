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
	// eraseBytes is the part of the reserve erases may use. The rest stays for prune and gap entries.
	eraseBytes = reserveBytes / 2
	readBuffer = 64 << 10
	maxOffset  = math.MaxInt64

	none      = 0
	one       = 1
	oneDay    = 24 * time.Hour
	oldest    = 0
	firstSeq  = 1
	emptyHash = ""
	noReason  = ""
	// below stands for any field below a path. No object has one of this name.
	below = ".\x00"

	// DefaultFloor is enough to look back at any release of the last week.
	DefaultFloor = 7 * oneDay

	// After damage at three starts within a day, the next one that finds more refuses.
	maxRuns      = 3
	repeatWindow = oneDay

	headFile    = "HEAD"
	damagedFile = "DAMAGED"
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
	knownFormat   = "%w: %w: %s"
	missingText   = "a segment is missing, with entries %d to %d"
	entriesText   = "%s, entries %d to %d"
	keptFormat    = "%s (%d bytes)"
	keptSeparator = ", "
	maxNamed      = 5
	fullFormat    = "%w: %d files set aside as damaged take %d bytes of it, the largest are %s: " +
		"copy them off the volume and delete them there, or raise features.releases.maxDiskMi"

	eraseFormat = "%w: the erase takes %d bytes, and of the %d reserved for erases %d are used. Nothing was erased"

	logPrefix    = "Releases: "
	logDamaged   = "a file of the release history is damaged and was set aside: %s"
	logRecovered = "%s ended in an entry that was never acknowledged: dropped %d bytes"
)

var (
	ErrLocked      = durable.ErrLocked
	ErrClosed      = errors.New("the ledger is closed")
	ErrStopped     = errors.New("the ledger stopped after a failed append it could not undo")
	ErrOtherWriter = errors.New("HEAD was changed by another writer")
	ErrFull        = errors.New("the ledger reached its size limit and has nothing left it may prune")
	ErrHead        = errors.New("HEAD does not match the segments")
	ErrBroken      = errors.New("the ledger is damaged")
	ErrRecorded    = errors.New("a gap records it")
	ErrRepeated    = errors.New("files of the release history were damaged at too many starts within a day")
	ErrOtherChain  = errors.New("the ledger does not hold the entry to go on from")

	errTorn       = errors.New("the last line is incomplete")
	errFormat     = errors.New("the line is not a hash and an entry")
	errJSON       = errors.New("the file is not readable as JSON")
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
