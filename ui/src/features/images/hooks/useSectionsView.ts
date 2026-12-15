import { useCallback, useState } from 'react';
import type { SectionsView } from '../models/compare';

const readView = (storageKey: string): SectionsView => {
  try {
    return globalThis.localStorage.getItem(storageKey) === 'tabs' ? 'tabs' : 'flat';
  } catch {
    return 'flat';
  }
};

/** Flat or tabs, kept in this browser under storageKey. */
export function useSectionsView(storageKey: string): [SectionsView, (view: SectionsView) => void] {
  const [view, setView] = useState(() => readView(storageKey));
  const choose = useCallback(
    (next: SectionsView) => {
      setView(next);
      try {
        globalThis.localStorage.setItem(storageKey, next);
      } catch {
        // Storage is blocked or full: the choice lasts until the page is left.
      }
    },
    [storageKey],
  );
  return [view, choose];
}
