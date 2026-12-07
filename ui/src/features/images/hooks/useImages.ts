import { useCallback, useEffect, useRef, useState } from 'react';
import logger from '../../../logging';
import { noop } from '../../../utils/helpers/noop';
import { pollWhileVisible } from '../../../utils/helpers/poll';
import { fetchImageInventory } from '../clients/images';
import { IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import type { ImageInventory } from '../models/images';
import { failureText } from '../utils/images';

export interface ImagesState {
  inventory: ImageInventory | null;
  // Set when the first answer (an inventory or a failure) arrives.
  loaded: boolean;
  error: string | null;
}

const INITIAL: ImagesState = { inventory: null, loaded: false, error: null };

// One poller for the page. A 304 keeps the inventory object, so nothing below re-renders; a
// failure after a first inventory keeps it on screen and the next poll tries again.
export function useImages(): ImagesState & { refresh: () => void } {
  const [state, setState] = useState<ImagesState>(INITIAL);
  const refreshRef = useRef<() => void>(noop);

  useEffect(() => {
    let etag = '';
    let canceled = false;

    const load = async (): Promise<void> => {
      try {
        const read = await fetchImageInventory(etag);
        if (canceled || read.kind === 'not-modified') return;
        etag = read.etag;
        setState({ inventory: read.inventory, loaded: true, error: null });
      } catch (error) {
        if (canceled) return;
        logger.error(IMAGES_TEXTS.LOAD_FAILED, error);
        const message = failureText(error, IMAGES_TEXTS.LOAD_FAILED);
        setState((prev) => (prev.inventory ? prev : { ...prev, loaded: true, error: message }));
      }
    };

    refreshRef.current = () => {
      etag = '';
      void load();
    };
    void load();
    const stopPolling = pollWhileVisible(() => void load(), IMAGES_CONFIG.POLL_MS);
    return () => {
      canceled = true;
      stopPolling();
    };
  }, []);

  const refresh = useCallback(() => refreshRef.current(), []);
  return { ...state, refresh };
}
