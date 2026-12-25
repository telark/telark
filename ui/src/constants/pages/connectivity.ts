import { DEFAULT_COLORS } from '../shared/colors';

export const CONNECTIVITY_CONSTANTS = {
  COLORS: {
    WARNING: DEFAULT_COLORS.WARNING,
  },
  // One state for every feature, whether the network or a service is down.
  UNREACHABLE: {
    TITLE: "Can't reach the server",
    MESSAGE:
      'Your connection dropped or the server is out of reach. Nothing was lost — reconnect and pick up where you left off.',
    RETRY_BUTTON: 'Try again',
    ACTION_TOOLTIP: 'Unavailable while the server is out of reach',
  },
} as const;
