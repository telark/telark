package errors

type Error string

const (
	// REST-related Errors.
	ErrRestMarshalPayload             Error = "error while marshaling JSON payload: %v"
	ErrRestEmptyRequestBody           Error = "empty request body"
	ErrRestUnmarshalResponseToGeneric Error = "error while unmarshaling JSON Response to Generic Response: %v"
	ErrRestUnmarshalResourceToJSON    Error = "error while unmarshaling resource to JSON: %v"
	ErrRestUnmarshalRequestBodyToJSON Error = "error while unmarshaling request body to JSON: %v"
	ErrRestReadResponseBody           Error = "error while reading response body: %v"
	ErrRestEncodeResponse             Error = "error while encoding response: %v"
	ErrRestParseRequestBody           Error = "error while parsing request body: %v"
	ErrRestDecodeResponse             Error = "error while decoding response: %v"
	ErrRestRequiredParam              Error = "the %s parameter is required in the URL path"

	// K8s-related Errors.
	ErrK8sSetClient        Error = "failed to set Kubernetes client: %v"
	ErrK8sCreateConfig     Error = "failed to create Kubernetes in-cluster config: %v"
	ErrK8sEmptyNsOrResName Error = "namespace or resourceName cannot be empty"

	// Resource-related Errors.
	ErrCreateRes         Error = "error while creating resource %s: %v"
	ErrGetRes            Error = "error while fetching resource %s: %v"
	ErrListRes           Error = "error while listing resources: %v"
	ErrUpdateRes         Error = "error while updating resource %s: %v"
	ErrDeleteRes         Error = "error while deleting resource %s: %v"
	ErrFilterRes         Error = "error while filtering resource: %v"
	ErrCheckResExistence Error = "error while checking resource existence"
	ErrResExists         Error = "resource already exists"
	ErrPatchRes          Error = "error while patching resource %s status: %s"

	// Build-related Errors.
	ErrResourceNameCannotBeEmpty Error = "resource name cannot be empty"

	// Common Errors.
	ErrInvalidAction Error = "invalid action."

	// Authorization-related Errors.
	ErrAuthzInitFailed         Error = "authz middleware initialization failed: %v"
	ErrAuthzServiceCallerUnset Error = "TELARK_SERVICE_CALLERS names no service account: %q"
	ErrAuthzServiceCallerTwice Error = "TELARK_SERVICE_CALLERS gives the service account %q to two services"
	ErrAuthzTokenReviewFailed  Error = "token review failed: %w"
	ErrAuthzIdentityMissing    Error = "the request carries no verified identity"
	ErrAuthzSessionExpired     Error = "session has expired"
	ErrAuthzUserNotActive      Error = "user account is not active"
	ErrAuthzUserSuspended      Error = "user account is suspended"
	ErrAuthzGroupSkipped       Error = "authz: skipping unreadable group %s: %v"
	ErrAuthzRoleSkipped        Error = "authz: skipping unreadable role %s: %v"

	// Authorization denials returned to the caller.
	ErrAuthzMissingSessionToken    Error = "a session token is required"
	ErrAuthzInvalidSession         Error = "the session is invalid or has expired"
	ErrAuthzForbidden              Error = "you do not have permission to perform this action"
	ErrAuthzInvalidServiceToken    Error = "the service token is invalid"
	ErrAuthzResolverUnavailable    Error = "authorization backend unavailable"
	ErrAuthzCSRFHeaderMissing      Error = "a request that changes something needs a session header or X-Requested-With"
	ErrAuthzSessionCookieDuplicate Error = "the request carries more than one session cookie"
	ErrAuthzFeatureDisabled        Error = "this feature is turned off on this install"

	// Text field checks returned to the caller as 400.
	ErrTextRequired      Error = "%s is required"
	ErrTextTooShort      Error = "%s must be at least %d characters"
	ErrTextTooLong       Error = "%s must be at most %d characters"
	ErrTextForbiddenChar Error = "%s contains a control or invisible character"
	ErrTextInvalidUTF8   Error = "%s is not valid UTF-8"
	ErrTextPattern       Error = "%s contains characters that are not allowed"
	ErrTextTooManyItems  Error = "%s holds at most %d items"
)
