package constants

const (
	// Covers kcore's manifest retry-on-transient (3 steps, backoff up to ~1.4s) plus one final
	// K8s GET.
	SnapshotFetchTimeoutMs = 5000
	// Held below the K8s rate-limiter budget so the fan-out does not starve other clients.
	SnapshotItemFetchConcurrency = 10
)
