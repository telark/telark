package constants

// Shared by the authz middleware that enforces these headers and the REST clients that send
// them, since neither package may import the other.
const (
	HeaderSessionToken = "X-Session-Token"
	HeaderServiceToken = "X-Service-Token"
	HeaderUserID       = "X-User-ID"
	HeaderUsername     = "X-Username"
	HeaderEmail        = "X-Email"
	HeaderCredentialID = "X-Credential-ID"
	// Auth's stamp on a passkey, session or identity write: the bootstrap generation it read when the ceremony began,
	// and the digest of the enrollment link that opened it, if one did. Only a peer service's call keeps them.
	HeaderAuthGeneration = "X-Auth-Generation"
	HeaderAuthLink       = "X-Auth-Link"
	// Any value: a page on another origin can't add it without a CORS preflight that fails.
	HeaderRequestedWith = "X-Requested-With"
	// The browser's session, HttpOnly: no script reads it, and x-ware turns it into X-Session-Token.
	CookieSession = "telark_session"
	// Browsers keep a __Host- cookie only if it is Secure, host-only and on Path=/, so no sibling host can plant it.
	CookieSessionHostPrefix = "__Host-"
)

const (
	// The pod's own ServiceAccount token, projected for ServiceTokenAudience: the kubelet rotates the file.
	EnvServiceTokenFile     = "TELARK_SERVICE_TOKEN_FILE"
	DefaultServiceTokenFile = "/var/run/secrets/telark.io/serviceaccount/token"
	ServiceTokenAudience    = "telark"
	// The ServiceAccounts a receiver takes service calls from, as "<service>=<account>" pairs.
	EnvServiceCallers = "TELARK_SERVICE_CALLERS"
	ServiceAuth       = "auth"
	ServiceDiscovery  = "discovery"
	ServiceNotifier   = "notifier"
	ServiceAnalyzer   = "analyzer"
	ServiceRegistry   = "registry"
	// One key per signer of Redis entries, so reading one Secret forges only that signer's entries.
	EnvAuthSigningKey   = "TELARK_AUTH_SIGNING_KEY"
	EnvEventsSigningKey = "TELARK_EVENTS_SIGNING_KEY"
	// The chart sets it when every passkey origin is https: the session cookie then takes CookieSessionHostPrefix.
	EnvSessionCookieHostPrefix = "SESSION_COOKIE_HOST_PREFIX"
)
