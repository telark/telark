import { fetchImageRepository } from '../clients/images';
import { IMAGE_DETAIL_TEXTS } from '../constants/images';
import type { ImageRepository } from '../models/images';
import { useKeyedRead } from './useKeyedRead';

export interface ImageRepositoryState {
  repository: ImageRepository | null;
  notFound: boolean;
  error: string | null;
}

// Reads one repository's versions and history; a new name or a retry reads again.
export function useImageRepository(name: string): ImageRepositoryState & { refresh: () => void } {
  const { data, ...rest } = useKeyedRead(
    name,
    fetchImageRepository,
    IMAGE_DETAIL_TEXTS.LOAD_FAILED,
  );
  return { repository: data, ...rest };
}
