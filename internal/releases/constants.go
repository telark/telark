package releases

import "time"

const (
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
)

const (
	emptyString   = ""
	pathDot       = "."
	pathOpen      = "["
	pathClose     = "]"
	valueKeyBytes = 32
	mask          = "<masked>"
	statusRoot    = "status"
	metadataRoot  = "metadata"
	nameKey       = "name"
	none          = 0
	minEntropy    = 4.0
)
