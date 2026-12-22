package ingest

// Receipt answers a stored batch.
type Receipt struct {
	Accepted int `json:"accepted"`
	Skipped  int `json:"skipped"`
}
