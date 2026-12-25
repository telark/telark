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

	ResourcePods = "pods"

	OldNone = "none"

	EntryGenesis = "genesis"
	EntryWrite   = "write"
	EntryAudit   = "audit"
	EntryAccess  = "access"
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
	EntryPeriod  = "no-values"
	// EntryRecovery notes a last record cut off by a crash. Its source still had it, so nothing is missing.
	EntryRecovery = "recovery"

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
	NoteUnwatched     = "while-not-watched"
	NoteFirstList     = "seen-in-first-list"
	NoteFinalizer     = "last-finalizer-removed"

	CauseLate = "late-event"
	CauseFile = "file-import"

	GapRelist     = "relist"
	GapRestart    = "restart"
	GapNamespace  = "new-namespace"
	GapSequence   = "lost-records"
	GapObject     = "changed-while-not-watched"
	GapDowntime   = "exporter-down"
	GapInput      = "audit-input-silent"
	GapDuplicate  = "reused-audit-id"
	GapLedgerFull = "ledger-full"
	GapContract   = "other-contract-version"
	GapDamaged    = "damaged-file"

	PruneAge  = "age"
	PruneDisk = "disk-limit"
)
