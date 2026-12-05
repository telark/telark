package bootstrap

import (
	"encoding/json"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
)

type OpenBody struct {
	Email       string `json:"email"`
	AuthRequest string `json:"authRequest"`
}

// AuthRequest names the object that asks for the reset: the exporter reads it back and takes the account from it.
type ResetBody struct {
	AuthRequest string `json:"authRequest"`
}

// Assertion is an anchored passkey's WebAuthn assertion over a challenge bound to the request and to the approval.
type ApproveBody struct {
	Assertion json.RawMessage `json:"assertion"`
}

type CancelBody struct {
	Reason string `json:"reason"`
}

// A recovery's passes: none set ends the account's sessions; Revoke, the last pass before the link, also deletes the
// passkeys saved after the wait's mark; Keep, the credential id the link registered, completes it.
type CompleteBody struct {
	Revoke bool   `json:"revoke,omitempty"`
	Keep   string `json:"keep,omitempty"`
}

// A freeze is named by the generation it set, so a call that names an earlier freeze changes nothing. POST takes
// RequestID; PATCH and DELETE take Generation, and a PATCH with LinkDigest lets that link's registration through for
// WindowSeconds.
type FreezeBody struct {
	RequestID     string `json:"requestId,omitempty"`
	Generation    int64  `json:"generation,omitempty"`
	LinkDigest    string `json:"linkDigest,omitempty"`
	WindowSeconds int    `json:"windowSeconds,omitempty"`
}

type FreezeResult struct {
	Generation int64 `json:"generation"`
}

// Enrolled: after a completed request, whether the account it concerns enrolled a passkey since.
type RequestResult struct {
	Request  telarkconfig.BootstrapRequest `json:"request"`
	Eligible bool                          `json:"eligible"`
	Enrolled bool                          `json:"enrolled"`
}

// GET bootstrap. NotifyAdmins: whether every Admin on ALL hears of the requests and reads them here; WaitHours: how long
// a request waits before it completes on its own.
type StatusResult struct {
	telarkconfig.BootstrapStatus
	NotifyAdmins bool `json:"notifyAdmins"`
	WaitHours    int  `json:"waitHours"`
}

// Action is approve, deny or add-passkey.
type AssertionBody struct {
	Action string `json:"action"`
}

// Assertion is an anchored passkey's WebAuthn assertion over a challenge bound to Passkey's credential id and public
// key and to IssuedAt, when auth verified the new credential: the exporter takes it only for a few minutes after.
type AddPasskeyBody struct {
	Passkey   authdata.Passkey `json:"passkey"`
	IssuedAt  string           `json:"issuedAt"`
	Assertion json.RawMessage  `json:"assertion"`
}

// What auth answers a passkey create with (202) when the pinned account must co-sign it: the assertion ceremony to
// run, with CredentialID as its id and Action as its action.
type CoSignResult struct {
	CredentialID string `json:"credentialId"`
	Action       string `json:"action"`
}
