import { useCallback, useEffect, useState } from 'react';
import logger from '../../../logging';
import { DATA_VIEW_ERROR_CONSTANTS as DVE } from '../../../components/shared/dataViewError.constants';
import { failureText, isNotFound } from '../utils/images';

export interface KeyedReadState<T> {
  data: T | null;
  notFound: boolean;
  error: string | null;
}

const INITIAL = { data: null, notFound: false, error: null };

interface Answer<T> {
  key: string;
  readKey: string;
  state: KeyedReadState<T>;
}

// This read's own answer, or the data of the last read of the same key while a refresh runs.
const isShown = <T>(answer: Answer<T> | null, key: string, readKey: string): answer is Answer<T> =>
  answer !== null &&
  (answer.readKey === readKey || (answer.key === key && answer.state.data !== null));

// Reads once per key and again on refresh. An answer counts only for its key, so a new key shows
// the loader, not the last answer, while a refresh keeps the data it reads again (never an error).
// `read` must keep its identity (a module function).
export function useKeyedRead<T>(
  key: string,
  read: (key: string) => Promise<T>,
  logText: string,
): KeyedReadState<T> & { refresh: () => void } {
  const [attempt, setAttempt] = useState(0);
  const readKey = `${attempt}:${key}`;
  const [answer, setAnswer] = useState<Answer<T> | null>(null);

  useEffect(() => {
    let canceled = false;
    const settle = (state: KeyedReadState<T>) => {
      if (!canceled) setAnswer({ key, readKey, state });
    };
    read(key).then(
      (data) => settle({ data, notFound: false, error: null }),
      (error: unknown) => {
        if (isNotFound(error)) {
          settle({ ...INITIAL, notFound: true });
          return;
        }
        logger.error(logText, error);
        settle({ ...INITIAL, error: failureText(error, DVE.LABELS.GENERIC_MESSAGE) });
      },
    );
    return () => {
      canceled = true;
    };
  }, [key, read, logText, readKey]);

  const refresh = useCallback(() => setAttempt((n) => n + 1), []);
  const state = isShown(answer, key, readKey) ? answer.state : INITIAL;
  return { ...state, refresh };
}
