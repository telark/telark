package authz

import (
	"errors"
	"net/http"
	"time"

	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	dataerrors "github.com/telark/telark/internal/api/errors"
)

// Stripped from every request before routing: they name an identity, so a
// caller-supplied value would let any client impersonate any user.
var spoofableHeaders = []string{
	constants.HeaderUserID,
	constants.HeaderUsername,
	constants.HeaderEmail,
	constants.HeaderAuthGeneration,
	constants.HeaderAuthLink,
}

// A ceremony's stamp fences writes on the bootstrap account, so only a peer service's call gets it back.
var stampHeaders = []string{constants.HeaderAuthGeneration, constants.HeaderAuthLink}

// Methods that change nothing, so a request a page on another origin forges with them gets nothing done.
var safeMethods = []string{http.MethodGet, http.MethodHead, http.MethodOptions}

// The verdicts a resolver that reached its backend answers with; any other
// error is an outage, which must never read as a revoked session or permission.
var (
	ErrNotFound       = shared.ErrNotFound
	ErrGone           = shared.ErrGone
	ErrSessionExpired = errors.New(string(dataerrors.ErrAuthzSessionExpired))
	ErrUserNotActive  = errors.New(string(dataerrors.ErrAuthzUserNotActive))
	ErrUserSuspended  = errors.New(string(dataerrors.ErrAuthzUserSuspended))
	verdicts          = []error{ErrNotFound, ErrGone, ErrSessionExpired, ErrUserNotActive, ErrUserSuspended}
)

var ErrServiceTokenInvalid = errors.New(string(dataerrors.ErrAuthzInvalidServiceToken))

const (
	errNilResolver     = "authz: Resolver is required"
	errNilRequirements = "authz: Requirements is required"
	errNilRouteKey     = "authz: RouteKey is required"
	ruleKeySeparator   = "."
	ruleKeySuffix      = "deny"
	constantTimeEq     = 1
	// The code auth refuses a suspended account's sign-in with, so a client handles both alike.
	refusalAccountSuspended = "account_suspended"
	refusalCSRFHeader       = "csrf_header_missing"
	// The dashboard explains this one in a sentence of its own, so the name is part of the API.
	refusalSessionCookieDuplicate = "session_cookie_duplicate"
	singleCookie                  = 1
	firstCookie                   = 0
	signatureSeparator            = "."
	// Part of every Redis entry signature: changing it invalidates every signed entry.
	signatureLabel   = "telark:authz-cache:v1:"
	requestLabel     = "request "
	requestSeparator = " "
	decimal          = 10
	int64Bits        = 64
	noNanoseconds    = 0
	// How far a signed request's time may lie from the receiver's clock.
	RequestSignatureWindow = 2 * time.Minute
	// Signatures a receiver remembers, about 270 calls a second over the window.
	RequestSeenCap = 1 << 15
	nonceSeparator = ","
	// A verified service on a route it doesn't call is a missing capability entry or a misused token.
	logCallerRefused = "authz: refused service %q on route %q, which doesn't list it as a caller"
)

const (
	// A deleted pod's token dies at the API server at once, and here at most this much later.
	serviceVerdictTTL = 60 * time.Second
	serviceVerdictCap = 1024
	callerSeparator   = ","
	callerAssignment  = "="
	accountUserFormat = "system:serviceaccount:%s:%s"
)

// Codes of a route the install's mode turns off; the dashboard reads them.
const (
	DisabledProtectionPlans = "protection_plans_disabled"
	DisabledRBAC            = "rbac_disabled"
	DisabledSingleAdmin     = "single_admin_disabled"
)
