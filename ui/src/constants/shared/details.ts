import { DEFAULT_COLORS } from './colors';
import { HEADER_LAYOUT } from '../layout/header';

export const SHARED_DETAILS_CONSTANTS = {
  LAYOUT: {
    PAGE_CONTAINER: {
      background: DEFAULT_COLORS.PAGE_BG,
      minHeight: HEADER_LAYOUT.MIN_HEIGHT,
      padding: '48px 24px 48px',
    },
    SECTION_CARD_BODY: {
      padding: 16,
    },
  },
  STATES: {
    ERROR_CONTAINER: {
      minHeight: '50vh',
      display: 'flex',
    },
  },
  MESSAGES: {
    LOADING: 'Loading...',
  },
} as const;
