import { APP_ROUTES } from '../../../constants';
import type { SnapshotDownloadFormat } from '../models';
import { LIST_PAGE } from '../../../constants/shared/pages';
import { SHARED_DETAILS_CONSTANTS } from '../../../constants/shared/details';

export const APPLICATIONS_DISCOVERY_STATUS_POLL_MS = 5000;
// A multiple of CARD_LAYOUT.CARDS_PER_ROW, so the grid's last row is full.
export const APPLICATIONS_PAGE_SIZE = 12;
export const APPLICATION_CHANGE_LOG_PAGE_SIZE = 10;
export const APPLICATION_TRACKING_ANNOTATION_PREFIX =
  'metadata.annotations.telark.io/last-modified';

// Manifests can be large: past this, the least recently opened one is evicted.
export const SNAPSHOT_MANIFEST_CACHE_LIMIT = 20;

// The manifest route answers in the format its Accept header names.
export const SNAPSHOT_DOWNLOAD_FORMATS: Record<
  SnapshotDownloadFormat,
  { label: string; accept: string; extension: string }
> = {
  json: { label: 'JSON', accept: 'application/json', extension: 'json' },
  yaml: { label: 'YAML', accept: 'application/yaml', extension: 'yaml' },
};
export const SNAPSHOT_DOWNLOAD_TIMEOUT_MS = 60_000;
// The name the exporter gives the file, for when a browser hides its Content-Disposition header.
export const SNAPSHOT_DOWNLOAD_FILE_NAME = (id: string, generation: number, extension: string) =>
  `${id}-G${generation}-snapshot.${extension}`;
// Discovery's identity labels, in its order (telark discovery derivation/helpers.go).
export const DISCOVERY_LABELS =
  'app.kubernetes.io/name, app.kubernetes.io/part-of, app.kubernetes.io/instance with app.kubernetes.io/component, or app';

export const DISCOVERY_LABELS_HINT = `Telark groups workloads by the label ${DISCOVERY_LABELS}.`;

export const ALL_EXCLUDED = (count: number): string =>
  count === 1
    ? '1 application is in an excluded namespace.'
    : `All ${count} applications are in excluded namespaces.`;

export const DISCOVERY_SETTINGS_ROUTE = `${APP_ROUTES.SETTINGS}/discovery`;

export const APPLICATIONS_CONSTANTS = {
  UI: {},
  MESSAGES: {
    LOADING: 'Loading applications…',
    SUCCESS: 'Applications loaded successfully!',
    RETRY_FAILED_ATTEMPT: 'Failed to fetch applications. Retrying...',
    RETRY_ATTEMPT_LOG: 'applications fetch retry attempt failed',
    NO_APPLICATIONS_TITLE: 'No applications found yet',
    NO_APPLICATIONS_DESCRIPTION:
      'Telark groups labeled workloads into applications. Discovery runs on its own.',
    HELP_TITLE: 'Nothing showing up?',
    HELP_STEPS: {
      LABELS: { TITLE: 'Label workloads', HELPER: 'Each needs an app label.' },
      NAMESPACE: { TITLE: 'Include namespaces', HELPER: 'Excluded ones are skipped.' },
      CHECK: { TITLE: 'Wait a minute', HELPER: 'New ones appear on their own.' },
    },
    CHECK_AGAIN: 'Check again',
    OPEN_DISCOVERY_SETTINGS: 'Open discovery settings',
    LAST_CHECKED: 'Last checked just now',
    ALL_EXCLUDED,
  },
  RETRY: {
    KEY: 'applications.fetch',
    MESSAGE_KEY: 'applications.fetch.retry',
  },
  LAYOUT: {},
} as const;

export const APPLICATION_DETAILS_CONSTANTS = {
  LAYOUT: SHARED_DETAILS_CONSTANTS.LAYOUT,
  STATES: SHARED_DETAILS_CONSTANTS.STATES,
  MESSAGES: {
    ...SHARED_DETAILS_CONSTANTS.MESSAGES,
    ERROR: "Couldn't load this application",
  },
} as const;

// Fills the row the other list pages give their tabs; reserved before the first status poll so the list below does not jump.
export const DISCOVERY_STATUS_BAR = {
  MIN_HEIGHT_PX: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX,
} as const;
