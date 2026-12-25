import { fetchNamedRepository } from '../clients/images';
import { IMAGE_DETAIL_TEXTS } from '../constants/images';
import type { ImageRepository } from '../models/images';
import { useKeyedRead } from './useKeyedRead';

export interface ImageRepositoryState {
  repository: ImageRepository | null;
  notFound: boolean;
  // More than one image has the name.
  ambiguous: boolean;
  error: string | null;
}

// Reads one repository's versions and history, by its full name or its image name; a new name or
// a retry reads again.
export function useImageRepository(name: string): ImageRepositoryState & { refresh: () => void } {
  const { data, notFound, ...rest } = useKeyedRead(
    name,
    fetchNamedRepository,
    IMAGE_DETAIL_TEXTS.LOAD_FAILED,
  );
  return {
    ...rest,
    repository: data?.repository ?? null,
    notFound: notFound || data?.matches === 0,
    ambiguous: data !== null && data.matches > 1,
  };
}
