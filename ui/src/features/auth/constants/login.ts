import { DOCS_URL } from '../../../constants';

export const LOGIN_CONSTANTS = {
  ERROR_PATTERNS: {
    NO_PASSKEYS: ['no passkeys found', 'no passkey found', 'no passkeys', 'no passkey'],
    EMAIL_SIGNS_IN_ANOTHER_WAY: ['already signs in another way'],
    EMAIL_AMBIGUOUS: ['more than one user holds this email'],
  },
  MESSAGES: {
    USER_NOT_FOUND: 'No account for this email yet. Register first, or check the address.',
    USER_NOT_FOUND_NO_SELF_REGISTRATION:
      'No account for this email. Check the address, or ask your administrator for an enrollment link.',
    NO_PASSKEYS:
      'This account has no passkey yet. Open the enrollment link your administrator sent you. Installed Telark yourself? Run the telark auth enroll command from the install notes.',
    LOST_PASSKEY:
      'Ask your administrator for a new enrollment link. If you are the only administrator, run the telark auth enroll command from the install notes.',
    ACCOUNT_SUSPENDED: 'Your Telark account is suspended. Contact your administrator.',
    BOOTSTRAP_PASSKEY_ONLY:
      "Google sign-in isn't available for the bootstrap administrator. Sign in with its passkey.",
    EMAIL_SIGNS_IN_ANOTHER_WAY:
      'This email belongs to an account that signs in another way, such as a passkey. Sign in that way, or contact your administrator.',
    EMAIL_AMBIGUOUS: 'More than one account uses this email. Contact your administrator.',
    NETWORK_ERROR: 'Network error. Please check your connection and try again.',
    TIMEOUT_ERROR: 'Request timed out. Please try again.',
    SERVER_ERROR: 'Server error. Please try again later.',
    CLIENT_ERROR: 'Invalid request. Please check your input and try again.',
    INVALID_RESPONSE: 'Invalid response from server. Please try again.',
  },
  TIMING: {
    MESSAGE_DURATION: 4,
  },
  WEBAUTHN: {
    USER_VERIFICATION: 'preferred',
    USER_VERIFICATION_DISCOURAGED: 'discouraged',
    CREDENTIAL_TYPE: 'public-key' as const,
    ATTESTATION: 'none',
    TIMEOUT: {
      VALIDATION_CHECK: 1000,
    },
    REGEX: {
      BASE64URL_TO_BASE64: {
        REPLACE_DASH: /-/g,
        REPLACE_UNDERSCORE: /_/g,
        REPLACE_WITH_PLUS: '+',
        REPLACE_WITH_SLASH: '/',
      },
      BASE64_TO_BASE64URL: {
        REPLACE_PLUS: /\+/g,
        REPLACE_SLASH: /\//g,
        REPLACE_TRAILING_EQUALS: /={1,2}$/,
        REPLACE_WITH_DASH: '-',
        REPLACE_WITH_UNDERSCORE: '_',
      },
    },
    ERROR_NAMES: {
      NOT_ALLOWED: 'NotAllowedError',
      INVALID_STATE: 'InvalidStateError',
      NOT_FOUND: 'NotFoundError',
      NOT_SUPPORTED: 'NotSupportedError',
      CONSTRAINT: 'ConstraintError',
    },
    MESSAGES: {
      NOT_SUPPORTED: 'WebAuthn is not supported in this browser',
      USER_CANCELED_AUTH: 'User canceled authentication',
      USER_CANCELED_REGISTRATION: 'User canceled registration',
      NO_CREDENTIAL_FOUND: 'User canceled authentication or no credential found',
      REGISTRATION_CANCELED: 'User canceled registration or credential creation failed',
      OPERATION_NOT_ALLOWED: 'The operation is not allowed',
      NOT_SUPPORTED_ERROR: 'WebAuthn is not supported',
      AUTHENTICATION_FAILED: 'Authentication failed',
      REGISTRATION_FAILED: 'Registration failed',
      UNSUPPORTED_RESPONSE_TYPE: 'Unsupported credential response type',
      CONSTRAINT_VALIDATION_FAILED: 'Constraint validation failed',
    },
  },
  PASSWORD: {
    SUBTITLE: 'Sign in as the admin with the password from the install notes',
    PLACEHOLDER: 'Admin password',
    REQUIRED: 'Enter the admin password',
    SUBMIT: 'Sign in',
    INVALID: 'Wrong password',
    RATE_LIMITED: 'Too many attempts. Wait a minute, then try again.',
    FAILED: 'Sign-in failed. Please try again.',
  },
  SESSION: {
    SET_FAILED: 'Could not keep you signed in. Allow this site to store data, then try again.',
  },
  UI: {
    TITLE: 'Sign in to your account',
    SUBTITLE: 'Welcome back. Choose your preferred method',
    EMAIL_PLACEHOLDER: 'Enter your email',
    BUTTON_LOADING: 'Authenticating...',
    BUTTON_SUBMIT: 'Authenticate',
    BUTTON_TEXT: 'Continue with Passkey',
    FOOTER_TEXT: "Don't have an account?",
    FOOTER_LINK: 'Create an account',
    NO_SELF_REGISTRATION_FOOTER_TEXT:
      'New here? Open the enrollment link your administrator sent you.',
    INSTALL_NOTES_LINK: 'Install notes',
    INSTALL_NOTES_URL: `${DOCS_URL}/guides/installing`,
    TERMS_TEXT: 'By continuing you agree to the',
    TERMS_LINK: 'license terms',
    TERMS_END: '.',
    TERMS_URL: `${DOCS_URL}/getting-started/license`,
    GOOGLE_BUTTON_TEXT: 'Continue with Google',
    GOOGLE_BUTTON_LOADING: 'Redirecting to Google...',
    GOOGLE_OR_SEPARATOR: 'or',
    BRAND_NAME: 'telark',
    BRAND_LOGO_SRC: '/telark-logo.svg',
    BRAND_HEADLINE: 'A protection gate for your Kubernetes applications',
    BRAND_TAGLINE:
      'Decide what can change an application, and when. See every change that got through, and why an app broke.',
    BRAND_TAGLINE_ACCENT: 'Passwordless by design. Unphishable by default.',
  },
  OIDC: {
    GOOGLE_SCOPE: 'openid email',
    GOOGLE_RESPONSE_TYPE: 'id_token',
    GOOGLE_AUTH_URL: 'https://accounts.google.com/o/oauth2/v2/auth',
    STATE_STORAGE_KEY: 'telark:oidc:google:state',
    STATE_BYTES: 32,
    FRAGMENT_ID_TOKEN: 'id_token',
    FRAGMENT_STATE: 'state',
    CALLBACK_ERROR: 'Google login failed. Please try again.',
    CALLBACK_SUCCESS: 'Signed in with Google successfully.',
  },
  LOGS: {
    AUTH_ERROR: 'Authentication error:',
    INVALID_RESPONSE_STRUCTURE: 'Invalid login response structure:',
  },
} as const;
