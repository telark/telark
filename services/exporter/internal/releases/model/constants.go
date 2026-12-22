package model

const (
	InputWebhook = "webhook"
	InputFile    = "file"

	VerbCreate     = "create"
	VerbUpdate     = "update"
	VerbPatch      = "patch"
	VerbDelete     = "delete"
	VerbCollection = "deletecollection"

	SubStatus = "status"
	SubScale  = "scale"
	SubExec   = "exec"
	SubAttach = "attach"

	OldNone = "none"

	EntryGenesis = "genesis"
	EntryWrite   = "write"
	EntryAudit   = "audit"
	EntryVerdict = "verdict"
	EntryAmend   = "amend"
	EntryStream  = "stream"
	EntryGap     = "gap"
	EntryScope   = "scope"
	EntryPolicy  = "policy"
	EntryInput   = "input"
	EntryCount   = "count"
	EntryErase   = "erase"
	EntryPrune   = "prune"

	OutcomeProven      = "proven"
	OutcomeApproximate = "approximate"
	OutcomeAuditGap    = "audit-gap"
	OutcomeWatchGap    = "watch-gap"
	OutcomeNotVerified = "not-verified"
	OutcomeOverload    = "not-checked-overload"
	OutcomeWithdrawn   = "withdrawn"

	BasisProduced = "produced-version"
	BasisReplaced = "replaced-version"
	BasisUID      = "uid"
	BasisManager  = "field-manager"
	BasisCount    = "count"

	NoteFailedRequest = "request-reported-failure"
	NoteRewrite       = "storage-rewrite"
	NoteCounted       = "one-of-several"
	NoteUnwatched     = "while-not-watched"
	NoteFirstList     = "seen-in-first-list"

	CauseLate = "late-event"
	CauseFile = "file-import"

	GapRelist     = "relist"
	GapRestart    = "restart"
	GapNamespace  = "new-namespace"
	GapSequence   = "lost-records"
	GapObject     = "changed-while-not-watched"
	GapDowntime   = "exporter-down"
	GapTorn       = "torn-write"
	GapInput      = "audit-input-silent"
	GapDuplicate  = "reused-audit-id"
	GapLedgerFull = "ledger-full"

	PruneAge  = "age"
	PruneDisk = "disk-limit"
)
