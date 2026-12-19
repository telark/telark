export const HTTP_STATUS = {
  SUCCESS: 200,
  ACCEPTED: 202,
  NOT_MODIFIED: 304,
  BAD_REQUEST: 400,
  UNAUTHORIZED: 401,
  FORBIDDEN: 403,
  NOT_FOUND: 404,
  CONFLICT: 409,
  GONE: 410,
  TOO_MANY_REQUESTS: 429,
  INTERNAL_SERVER_ERROR: 500,
  SERVICE_UNAVAILABLE: 503,
} as const;

export const ERROR_CODES = {
  NETWORK: 'ERR_NETWORK',
  TIMEOUT: 'ECONNABORTED',
} as const;

// The `code` a refusal carries: match on it, never on the message wording.
export const AUTH_REFUSAL_CODES = {
  ACCOUNT_SUSPENDED: 'account_suspended',
  BOOTSTRAP_PASSKEY_ONLY: 'bootstrap_passkey_only',
  EMAIL_RESERVED: 'email_reserved',
  USER_NOT_FOUND: 'user_not_found',
  ENROLL_LINK_RECOVERY: 'enroll_link_recovery',
  SESSION_COOKIE_DUPLICATE: 'session_cookie_duplicate',
} as const;

// Raised by the API client when any request is refused for a suspended account.
export const ACCOUNT_SUSPENDED_EVENT = 'accountSuspended';

// Raised when an event stream is refused (401 or 403): the session check runs at once instead of at its next tick.
export const SESSION_CHECK_EVENT = 'sessionCheck';
