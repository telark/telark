import { fetchApplicationImages } from '../clients/images';
import { APP_IMAGES_TEXTS } from '../constants/images';
import { useKeyedRead } from './useKeyedRead';

// The containers of one application's workloads; an unknown application reads as not found.
export const useApplicationImages = (application: string) =>
  useKeyedRead(application, fetchApplicationImages, APP_IMAGES_TEXTS.LOAD_FAILED);
