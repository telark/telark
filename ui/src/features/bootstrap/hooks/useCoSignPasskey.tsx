import React, { useCallback, useRef, useState } from 'react';
import { ActionConfirmModal } from '../../../components/display/modal';
import { extractErrorMessage, SentenceCase } from '../../../utils/helpers/format';
import { AUTH_ERROR_MESSAGES } from '../../auth/constants';
import type { CoSignPasskey } from '../../auth/models';
import { BOOTSTRAP_TEXTS as T } from '../constants/bootstrap';
import { coSignPasskey } from '../utils/decide';

// A co-sign failure never carries its request's status: the create's callers would read it as
// their own (a 409 as a name conflict).
export class CoSignError extends Error {}

interface UseCoSignPasskeyReturn {
  coSign: CoSignPasskey;
  modal: React.ReactNode;
}

// The second passkey prompt gets a reason and a click of its own, which some browsers require
// before they show a prompt.
export const useCoSignPasskey = (offsetRight?: number): UseCoSignPasskeyReturn => {
  const [open, setOpen] = useState(false);
  const answer = useRef<(confirmed: boolean) => void>(() => undefined);

  const coSign = useCallback<CoSignPasskey>(async (credentialId) => {
    const confirmed = await new Promise<boolean>((resolve) => {
      answer.current = resolve;
      setOpen(true);
    });
    setOpen(false);
    if (!confirmed) throw new CoSignError(T.CO_SIGN_FAILED(T.CO_SIGN_CANCELED));
    try {
      return await coSignPasskey(credentialId);
    } catch (err) {
      const reason = extractErrorMessage(err, AUTH_ERROR_MESSAGES.AUTHENTICATION_FAILED);
      throw new CoSignError(T.CO_SIGN_FAILED(SentenceCase(reason)), { cause: err });
    }
  }, []);

  const modal = (
    <ActionConfirmModal
      open={open}
      // The modal also closes after a confirm, which the settled answer ignores.
      onClose={() => answer.current(false)}
      onConfirm={() => answer.current(true)}
      title={T.CO_SIGN_TITLE}
      action={T.CO_SIGN_CONFIRM}
      resourceName=""
      customMessage={T.CO_SIGN_MESSAGE}
      danger={false}
      getContainer={() => document.body}
      offsetRight={offsetRight}
    />
  );

  return { coSign, modal };
};
