package scanner

import "github.com/telark/telark/internal/rest/base"

// Signed with the scanner key (x-ware/authz.SignRequest), never with a ServiceAccount token.
const (
	Scans    base.Endpoint = "scans"
	Diff     base.Endpoint = "scans/diff"
	Findings base.Endpoint = "scans/{digest}/findings"
	// The registry reader's: the repositories a scan waits for a pull token of, and its answers.
	Pulls base.Endpoint = "pulls"
)
