package bootstrap

import authdata "github.com/telark/telark/internal/data/auth"

type waitError string

// The pinned account's new passkey between its registration and its co-sign: the stamp of the ceremony that registered
// it, and when auth verified it, which the co-sign binds.
type heldPasskey struct {
	Passkey  authdata.Passkey `json:"passkey"`
	Stamp    authdata.Stamp   `json:"stamp"`
	IssuedAt string           `json:"issuedAt"`
}
