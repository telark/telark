import type { JsonBodyType } from 'msw';
import { Endpoints } from '../../constants';
import type { AuthConfigData } from '../../features/auth/models';
import type { ResolvedRole } from '../../features/auth/models/permissions';
import { BOOTSTRAP_CONSTANTS } from '../../features/bootstrap/constants/bootstrap';
import { mockEndpoint } from '../api';

/** The public sign-in settings the login and register pages read. Self-registration is on. */
export const mockAuthConfig = (config: Partial<AuthConfigData> = {}) =>
  mockEndpoint('auth', Endpoints.AUTH.CONFIG.GET, {
    data: { selfRegistrationEnabled: true, oidcEnabled: false, ...config },
  });

/** The signed-in user's resolved permissions. */
export const mockMyPermissions = (userID = 'user-1', roles: ResolvedRole[] = []) =>
  mockEndpoint('auth', Endpoints.AUTH.PERMISSIONS.GET, { userID, roles: roles as never });

const HELD_PASSKEY = 'held-credential';

/**
 * The bootstrap account's new passkey: auth holds it (a 202) until a passkey the account has
 * co-signs it, and the co-sign's finish answers `answer` with `status`.
 */
export const mockCoSign = (answer: JsonBodyType, status = 200) => {
  mockEndpoint(
    'auth',
    Endpoints.AUTH.PASSKEYS.CREATE,
    { credentialId: HELD_PASSKEY, action: BOOTSTRAP_CONSTANTS.ACTION.ADD_PASSKEY },
    { status: 202 },
  );
  return {
    start: mockEndpoint('auth', Endpoints.BOOTSTRAP.ASSERT_START(HELD_PASSKEY), {
      options: { publicKey: { challenge: 'Y2hhbGxlbmdl', allowCredentials: [] } },
    }),
    finish: mockEndpoint<{ action: string }>(
      'auth',
      Endpoints.BOOTSTRAP.ASSERT_FINISH(HELD_PASSKEY),
      answer,
      { status },
    ),
  };
};
