package constants

const (
	DefaultSnapshotsMaxPerApp = 5
	DefaultInitValue          = 0
	SingleItem                = 1
	EmptyString               = ""
)

// A bound challenge is ChallengeRandomBytes of randomness followed by its binding, the digest of what the passkey
// holder signs for: auth builds it and the exporter derives it again.
const (
	ChallengeRandomBytes      = 32
	ChallengeBindingLabel     = "telark-bootstrap-request-v1"
	ChallengeBindingSeparator = "\x00"
)
