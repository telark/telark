import { authenticateWithPasskey, extractLoginOptions } from '../../auth/utils';
import type { CreatePasskeyResponse } from '../../auth/models';
import { finishAssertion, startAssertion } from '../clients/bootstrap';
import { BOOTSTRAP_CONSTANTS as C } from '../constants/bootstrap';
import type { AssertionAction, BootstrapAction, BootstrapRequestResult } from '../models/bootstrap';

// A fresh, user-verified passkey assertion over this id and this action: no session is created or used.
const signFor = async <T>(id: string, action: AssertionAction): Promise<T> => {
  const options = extractLoginOptions(await startAssertion(id, action));
  const credential = await authenticateWithPasskey(options);
  return await finishAssertion<T>(id, action, credential);
};

export const decideRequest = (
  requestId: string,
  action: BootstrapAction,
): Promise<BootstrapRequestResult> => signFor(requestId, action);

// Auth holds the new passkey under its credential id, and the exporter saves it once the assertion verifies.
export const coSignPasskey = (credentialId: string): Promise<CreatePasskeyResponse> =>
  signFor(credentialId, C.ACTION.ADD_PASSKEY);
