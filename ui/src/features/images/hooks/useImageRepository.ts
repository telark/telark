import { useCallback, useEffect, useState } from 'react';
import logger from '../../../logging';
import { DATA_VIEW_ERROR_CONSTANTS as DVE } from '../../../components/shared/dataViewError.constants';
import { fetchImageRepository } from '../clients/images';
import { IMAGE_DETAIL_TEXTS } from '../constants/images';
import type { ImageRepository } from '../models/images';
import { failureText, isNotFound } from '../utils/images';

export interface ImageRepositoryState {
  repository: ImageRepository | null;
  notFound: boolean;
  error: string | null;
}

const INITIAL: ImageRepositoryState = { repository: null, notFound: false, error: null };

// Reads one repository's versions and history; a new name or a retry reads again. An answer
// counts only for the read it belongs to, so a new read shows the loader, not the last answer.
export function useImageRepository(name: string): ImageRepositoryState & { refresh: () => void } {
  const [attempt, setAttempt] = useState(0);
  const readKey = `${attempt}:${name}`;
  const [answer, setAnswer] = useState<{ key: string; state: ImageRepositoryState } | null>(null);

  useEffect(() => {
    let canceled = false;
    const settle = (state: ImageRepositoryState) => {
      if (!canceled) setAnswer({ key: readKey, state });
    };
    fetchImageRepository(name).then(
      (repository) => settle({ repository, notFound: false, error: null }),
      (error: unknown) => {
        if (isNotFound(error)) {
          settle({ ...INITIAL, notFound: true });
          return;
        }
        logger.error(IMAGE_DETAIL_TEXTS.LOAD_FAILED, error);
        settle({ ...INITIAL, error: failureText(error, DVE.LABELS.GENERIC_MESSAGE) });
      },
    );
    return () => {
      canceled = true;
    };
  }, [name, readKey]);

  const refresh = useCallback(() => setAttempt((n) => n + 1), []);
  const state = answer?.key === readKey ? answer.state : INITIAL;
  return { ...state, refresh };
}
