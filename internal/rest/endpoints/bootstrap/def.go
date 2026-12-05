package bootstrap

import "github.com/telark/telark/internal/rest/base"

// Served by the exporter, the only writer of the pin and the requests (TelarkConfig status).
const (
	GetBootstrap    base.Endpoint = "bootstrap"
	OpenRequest     base.Endpoint = "bootstrap/requests"
	ApproveRequest  base.Endpoint = "bootstrap/requests/{id}/approve"
	CancelRequest   base.Endpoint = "bootstrap/requests/{id}/cancel"
	CompleteRequest base.Endpoint = "bootstrap/requests/{id}/complete"
	// The fence on the pinned account's writes: POST freezes it, PATCH extends the freeze or hands it to a link, DELETE
	// ends it.
	Freeze base.Endpoint = "bootstrap/freeze"
	// The cluster owner's reset: the pinned account loses its passkeys, sessions and anchor at once.
	ResetAccount base.Endpoint = "bootstrap/reset"
	// A passkey the pinned account adds once it has an anchor: an anchored passkey signs for it.
	AddPasskey base.Endpoint = "bootstrap/passkeys"
)

// What an assertion of the pinned account signs for, as its challenge's binding names it. A decision is on the request
// the ceremony's id names, a co-sign on the new passkey whose credential id it is. A sign-in runs no approval
// ceremony: its binding names the session it opens.
const (
	ActionApprove    = "approve"
	ActionDeny       = "deny"
	ActionAddPasskey = "add-passkey"
	ActionSignIn     = "sign-in"
)

// The approval ceremony, served by auth: a passkey assertion with no sign-in, bound to the request and the action.
const (
	StartAssertion  base.Endpoint = "auth/bootstrap/requests/{id}/assert/start"
	FinishAssertion base.Endpoint = "auth/bootstrap/requests/{id}/assert/finish"
)
