package shared

type (
	Type       string
	SyncStatus string
)

const (
	Application       Type       = "Application"
	SyncStatusSuccess SyncStatus = "success"
	SyncStatusFailed  SyncStatus = "failed"
)
