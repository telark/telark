package releases

import "time"

const (
	// Contract is the version of the stream format. Another one is refused, never guessed at.
	Contract = 1

	Stream   = "release:writes"
	Group    = "exporter"
	FieldRec = "rec"

	EventAdded    = "ADDED"
	EventModified = "MODIFIED"
	EventDeleted  = "DELETED"

	KindWrite    = "write"
	KindOpen     = "open"
	KindClose    = "close"
	KindProgress = "progress"
	KindLoss     = "loss"
	KindScope    = "scope"
	KindPolicy   = "policy"

	OpAdd    = "add"
	OpRemove = "remove"
	OpChange = "change"

	SideOld  = "old"
	SideNew  = "new"
	SideName = "name"

	// Why a value was not stored. None of them says anything about its content.
	WhyOff      = "off"
	WhyNoKey    = "no-key"
	WhyFailed   = "failed"
	WhyTooLarge = "too-large"
	WhySecret   = "secret"

	// Why a stream opened: its start, a new list after the watch broke, records lost on the way, or an unexpected resume.
	OpenStart     = "start"
	OpenNamespace = "new-namespace"
	OpenRelist    = "relist"
	OpenLost      = "lost-records"
	OpenJump      = "unexpected-resume"

	// One Valkey entry stays small whatever a user writes: Valkey also holds sessions, locks and caches.
	MaxRecordBytes = 64 << 10
	MaxValueBytes  = 4 << 10
	MaxFieldPaths  = 200
	BaselineChunk  = 100
	ProgressChunk  = 200
	MaxQueueBytes  = 16 << 20
	StreamMaxLen   = 50_000
	StreamMaxBytes = 64 << 20

	ProgressInterval = 30 * time.Second

	SecretKind = "Secret"

	// EpochKey holds the signed erase epoch. The exporter writes it, the recorders read it.
	EpochKey = "release:epoch"
	// EpochGrace is how far a watch may lag: only a bookmark that much after an epoch was read proves a write is newer.
	EpochGrace = time.Minute

	// Each key is a Secret mounted as a directory, so a pod starts without it and sees it once it is filled.
	ValueKeyDir     = "/etc/telark/release-keys/value"
	HashKeyDir      = "/etc/telark/release-keys/fingerprint"
	KeyFileCurrent  = "current"
	KeyFilePrevious = "previous"

	// The chart schema holds the same limits. Each value is matched against every entry.
	SettingHiddenNames     = "features.releases.hiddenNames"
	SettingHiddenPatterns  = "features.releases.hiddenPatterns"
	MaxHiddenNames         = 50
	MaxHiddenNameLength    = 64
	MaxHiddenPatterns      = 20
	MaxHiddenPatternLength = 256
)

const (
	emptyString  = ""
	pathDot      = "."
	pathOpen     = "["
	pathClose    = "]"
	hiddenMark   = "#"
	hiddenBytes  = 16
	keyBytes     = 32
	keyIDBytes   = 8
	redacted     = "<redacted>"
	boundFormat  = "%d %d %d %q"
	decimal      = 10
	epochBits    = 64
	statusRoot   = "status"
	metadataRoot = "metadata"
	nameKey      = "name"
	nameGap      = "[-_.]?"
	none         = 0
	minEntropy   = 4.0
	secretMargin = 4 << 10

	// Each use of a key hashes under its own label, so a hash made for one never stands for another.
	domainKey    = "telark/releases/map-key/1\n"
	domainValue  = "telark/releases/value/1\n"
	domainObject = "telark/releases/object/1\n"
	domainSeal   = "telark/releases/seal/1\n"
	domainID     = "telark/releases/key-id/1\n"
	domainHashID = "telark/releases/hash-key-id/1\n"
)
