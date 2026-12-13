package constants

import (
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
)

const (
	BootstrapRequestIDBytes = 8
	BootstrapRequestsKept   = 20
	BootstrapAnchorKept     = 50
	BootstrapWriteAttempts  = 5
	IdentityProviderPasskey = "passkey"
	PrefixBootstrap         = "Bootstrap: "
	BootstrapDisplayName    = "Bootstrap account"
	// No object name holds a colon, so no resource's lock shares this one.
	BootstrapRequestsLock = "bootstrap:requests"
	FieldPublicKey        = "publicKey"
	FieldBackupEligible   = "backupEligible"
	FieldPasskey          = "passkey"
)

const (
	// A freeze ends on its own after this long unless its run extends it, so a run that stopped leaves no account frozen.
	BootstrapFreezeTTL = 2 * time.Minute
	// The longest a link's freeze may last, whatever auth asks for.
	BootstrapFreezeMaxWindow = 15 * time.Minute
	// An auth replica from before the stamp sends none and knows of no freeze, so a write of its own may reach the
	// exporter this long after a freeze ended. One release only: the next refuses every unstamped write on the account.
	BootstrapUnstampedGrace = 45 * time.Second
	// How far from the exporter's clock the time a co-sign or a sign-in binds may be, so a kept proof opens nothing later.
	BootstrapCoSignWindow = 5 * time.Minute
)

const (
	ErrBootstrapUnsigned        errors.Error     = "the bootstrap account adds a passkey only with the co-sign of one it already has"
	ErrBootstrapCoSign          errors.Error     = "the co-sign doesn't verify: one of the bootstrap account's passkeys must sign for this one"
	ErrBootstrapApprovalProof   errors.Error     = "the approval doesn't verify: one of the bootstrap account's passkeys must sign for it"
	ErrBootstrapSessionProof    errors.Error     = authdata.ErrSessionUnproven
	ErrBootstrapNoAnchor        errors.Error     = "only the pinned bootstrap account adds a co-signed passkey, once it has one anchored"
	ErrBootstrapAnchored        errors.Error     = "this passkey is already anchored"
	ErrBootstrapAnchorFull      errors.Error     = "the bootstrap account's anchor is full: delete a passkey first"
	ErrBootstrapPasskeyRequired errors.Error     = "passkey is required"
	ErrBootstrapDeviceBound     errors.Error     = "the bootstrap account takes only device-bound passkeys: this one can be synced or backed up"
	ErrDeviceBoundOnlyInvalid   errors.Error     = "%s must be true or false, not %q"
	ErrBootstrapUnanchor        errors.Error     = "removing the passkey %q of the bootstrap account %s from the anchor failed: %v"
	InfBootstrapCoSigned        messages.Message = "anchored the passkey %q of the bootstrap account %s, co-signed by %q"
	InfBootstrapUnanchored      messages.Message = "removed the passkey %q of the bootstrap account %s from the anchor"
)

const (
	ErrBootstrapPinned          errors.Error = "the bootstrap account is pinned: only a completed auth request for a replacement moves the marker"
	ErrBootstrapNotPinned       errors.Error = "no bootstrap account is pinned yet, so an auth request acts at once"
	ErrBootstrapNoRequest       errors.Error = "no auth request with this id is the newest"
	ErrBootstrapNotPending      errors.Error = "this auth request is not pending"
	ErrBootstrapExpired         errors.Error = "this auth request passed its %d-hour mark"
	ErrBootstrapNotEligible     errors.Error = "this auth request needs %d hours with no bootstrap sign-in, or its approval if a replacement"
	ErrBootstrapEnrolled        errors.Error = "a passkey was enrolled since this request completed: run telark auth enroll to open a new one"
	ErrBootstrapReissueOver     errors.Error = "this request completed more than 24 hours ago: run telark auth enroll to open a new one"
	ErrBootstrapNoTarget        errors.Error = "the account this replacement names doesn't exist: run telark auth enroll again"
	ErrBootstrapReason          errors.Error = "the reason must be signed-in or denied"
	ErrBootstrapEmailRequired   errors.Error = "email is required"
	ErrBootstrapAuthRequestName errors.Error = "authRequest is required"
	ErrBootstrapAuthRequestOff  errors.Error = "the auth request names another email or has already run"
	ErrAuthRequestWaitInvalid   errors.Error = "%s must be a whole number of hours, at least 1, not %q"
	ErrSessionExpiryInvalid     errors.Error = "%s must be a whole number of hours, at least 1, not %q"
	ErrBootstrapStatusRead      errors.Error = "reading the bootstrap status failed: %v"
	ErrBootstrapStatusWrite     errors.Error = "writing the bootstrap status failed: %v"
	ErrBootstrapStatusInvalid   errors.Error = "the stored bootstrap status is invalid: %v"
	ErrBootstrapWriteContended  errors.Error = "the bootstrap status kept changing: try again"
	ErrBootstrapStatusPruned    errors.Error = "TelarkConfig didn't keep status.bootstrap: upgrade the telark-crds chart first"
	ErrBootstrapMarkerWrite     errors.Error = "setting the bootstrap marker of %s failed: %v"
	ErrBootstrapIdentitiesWrite errors.Error = "removing the passkey sign-ins of %s failed: %v"
	ErrBootstrapPinFailed       errors.Error = "pinning the bootstrap account %s failed, so auth requests are refused " +
		"until the exporter pins it at its next start: %v"
	ErrBootstrapRecoveryApproval errors.Error = "a recovery can't be approved: it completes %d hours after it opened " +
		"unless the bootstrap account signs in or denies it"
	ErrBootstrapKeep             errors.Error     = "the passkey to keep isn't the bootstrap account's, registered after this recovery's %d-hour mark"
	ErrBootstrapNoticeAdmins     errors.Error     = "listing the Admins on ALL failed, so only the bootstrap account got this auth request notice: %v"
	WarnBootstrapMarkersFailed   messages.Message = "clearing the bootstrap marker of other accounts failed: %v"
	WarnBootstrapNoticeFailed    messages.Message = "listing who an auth request notice goes to failed: %v"
	WarnBootstrapReconcileFailed messages.Message = "[startup] reconciling the bootstrap pin failed, retried at the next start: %v"
	InfBootstrapPinned           messages.Message = "pinned the bootstrap account %s"
	InfBootstrapRequest          messages.Message = "auth request %s (%s, opened by %q): %s, cause: %s"
	MsgBootstrapStatusRead       messages.Message = "bootstrap status read"
	MsgBootstrapRequestUpdated   messages.Message = "auth request updated"
	ErrBootstrapFrozen           errors.Error     = "the bootstrap account is being recovered: only its enrollment link registers a passkey now"
	ErrBootstrapStale            errors.Error     = "the bootstrap account was frozen or recovered since this began: start again"
	ErrBootstrapFreezeLost       errors.Error     = "this freeze ended, or a later one replaced it"
	ErrBootstrapFreezeRequest    errors.Error     = "requestId is required"
	ErrBootstrapFreezeWindow     errors.Error     = "windowSeconds must be positive with a linkDigest"
	WarnBootstrapAnchorFailed    messages.Message = "anchoring the passkeys of the bootstrap account failed, retried at the next start: %v"
	InfBootstrapAnchored         messages.Message = "anchored %d passkeys of the bootstrap account %s"
	InfBootstrapFrozen           messages.Message = "froze the bootstrap account for auth request %s, generation %d"
	InfBootstrapThawed           messages.Message = "the freeze of generation %d ended"
	MsgBootstrapFreezeUpdated    messages.Message = "bootstrap freeze updated"
	ErrBootstrapNotReset         errors.Error     = "the auth request doesn't ask for a reset, names another account or has already run"
	InfBootstrapReset            messages.Message = "reset the bootstrap account %s for auth request %s, created by %q: its passkeys, " +
		"sessions and anchor are gone, generation %d"
	MsgBootstrapReset messages.Message = "bootstrap account reset"
)

// What a request's log line names: its new state (a canceled one with its reason), or the link an auth request is issuing.
const (
	BootstrapLogCanceled      = "%s (%s)"
	BootstrapLogLinkIssued    = "issuing a link"
	BootstrapLogLinkReissued  = "issuing a link again"
	BootstrapCauseAuthRequest = "auth request"
	BootstrapRequesterUnknown = "unknown"
	BootstrapCausePasskey     = "passkey"
	BootstrapCauseSignIn      = "sign-in"
	BootstrapCauseWaitElapsed = "%d hours"
)

const (
	NotifBootstrapOpenedTitle   = "Auth request opened"
	NotifBootstrapOpenedRecover = "%s opened an auth request to recover the bootstrap account. The request completes on its own " +
		"%d hours after it opened, unless the bootstrap account signs in or denies it on the auth request page first."
	NotifBootstrapOpenedReplace = "%s opened an auth request to make %s the bootstrap account. "
	NotifBootstrapOpenedMasked  = "%s opened an auth request to make another account the bootstrap account. "
	NotifBootstrapOpenedRule    = "The request completes when the bootstrap account approves it with a passkey, or " +
		"after %d hours without a sign-in. A sign-in by the bootstrap account cancels it."
	NotifBootstrapCanceledTitle    = "Auth request canceled"
	NotifBootstrapCanceledSignedIn = "The bootstrap account signed in, which canceled the request."
	NotifBootstrapCanceledDenied   = "The bootstrap account denied the request with a passkey."
	NotifBootstrapCanceledExpired  = "The bootstrap account signed in after the request opened, so it ended once its %d hours passed."
	NotifBootstrapCompletedTitle   = "Auth request completed"
	NotifBootstrapCompletedRecover = "The auth request recovered the bootstrap account: only the passkey its link registered is left, " +
		"and no session."
	NotifBootstrapCompletedReplaced = "%s is now the bootstrap account."
	NotifBootstrapCompletedMasked   = "Another account is now the bootstrap account."
	NotifBootstrapReissuedTitle     = "An auth request is issuing a link again"
	NotifBootstrapReissuedMessage   = "An auth request is issuing a new enrollment link for the account a completed replacement made the " +
		"bootstrap account. It can for 24 hours after completion, until that account has a passkey."
	NotifBootstrapResetTitle   = "Bootstrap account reset"
	NotifBootstrapResetMessage = "%s reset the bootstrap account with telark auth reset, which needs no wait: every passkey and " +
		"session of the account is gone, and an enrollment link valid 10 minutes is being issued for it."
	NotifBootstrapIssuedTitle   = "An auth request is issuing a link"
	NotifBootstrapIssuedMessage = "An auth request is issuing an enrollment link for the bootstrap account, valid 10 minutes. Its passkeys " +
		"stay until a passkey is registered with the link, which then removes every other passkey and session."
)
