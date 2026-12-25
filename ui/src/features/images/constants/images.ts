import { MENU_LABELS } from '../../../constants';
import { pluralize } from '../../../utils/helpers/format';
import type { RequiredPermission } from '../../../interfaces/shared';

// Here until the permission engine lists it with the other ACTION_PERMISSIONS.
export const IMAGES_PERMISSIONS: { VIEW: RequiredPermission; SCAN: RequiredPermission } = {
  VIEW: { scope: 'images', level: 'ReadOnly' },
  SCAN: { scope: 'images', level: 'Contributor' },
};

const ageInDays = (days: number) => (days < 1 ? 'less than a day' : pluralize(days, 'day'));

const limitText = (limit?: string) => (limit ? `${limit} limit` : 'no limit');

export const IMAGES_CONFIG = {
  // Discovery collects every 5 minutes by default; a minute keeps a new pass under a minute old.
  POLL_MS: 60_000,
  PAGE_SIZE: 20,
  PAGE_SIZE_OPTIONS: [20, 50, 100],
  // A sha256 or sha512 hex value, cut to this many characters for display.
  SHORT_DIGEST_CHARS: 12,
  // Application pills: a Ledger cell holds two beside its "+N", a card three.
  MAX_LIST_APPS: 2,
  MAX_CARD_APPS: 3,
  // A card's first row is a pill tall, so a card that says Newest in text lines up with its row.
  CARD_HEADER_MIN_PX: 22,
  // Beside the first-collection page's title (24px text).
  COLLECTING_SPINNER_SIZE: 20,
  // Usage at this share of its limit turns the meter amber; only a limit can be hit.
  USAGE_WARN_RATIO: 0.8,
  PERCENT: 100,
  // Memory in MiB, as Kubernetes shows it; registry sizes in decimal MB, as registries do.
  BYTES_PER_MIB: 1024 * 1024,
  BYTES_PER_MB: 1_000_000,
  DEFAULT_VIEW: 'packages',
  // The Versions table's, measured at 1440px with the sidebar open (1084px, less the selection
  // column): every mock column fits there. Running in has no width (this is its floor) and takes the rest.
  VERSION_COLUMN_WIDTHS: {
    TAG: 184,
    BUILT: 160,
    TRAILS: 104,
    RUNNING_IN: 200,
    VULNERABILITIES: 176,
    CPU: 152,
    MEMORY: 152,
    RESTARTS: 88,
  },
  // Compare reads two versions, so the Versions table keeps two picked.
  COMPARE_PICKS: 2,
  // The Applications tab's table. Workload has no width and takes the rest.
  PULL_COLUMN_WIDTHS: { APPLICATION: 240, WORKLOAD: 240, SECRETS: 280 },
  // The History table's, measured at 1440px with the sidebar open (1084px): every column fits
  // there, and the last optional ones drop out below it. Workload has no width and takes the rest.
  HISTORY_COLUMN_WIDTHS: {
    WHEN: 176,
    WORKLOAD: 200,
    CONTAINER: 128,
    TAG: 112,
    FROM: 144,
    TO: 144,
    TAG_MOVED: 112,
  },
  // Count, filter, search and its button, like the plan reports toolbar (measured there).
  TOOLBAR_COMPACT_WIDTH: { DEFAULT: 530, BULK: 530 },
  REPOSITORY_MIN_PX: 200,
  // The Ledger's, measured at 1440px with the sidebar open (1084px): every mock column fits there.
  // Lowest priority last: dropped first when the table runs out of room.
  COLUMN_WIDTHS: {
    REPOSITORY: 200,
    VERSIONS: 140,
    APPLICATIONS: 224,
    VULNERABILITIES: 176,
    MEMORY: 150,
    OLDEST_TRAILS: 120,
    PULL_SECRET: 160,
    PODS: 72,
    HEALTH: 96,
  },
  // The memory-of-request bar: its track runs past the largest of use, request and limit.
  REQUEST_BAR: {
    CARD_PX: 140,
    LEDGER_PX: 110,
    TRACK_HEADROOM: 1.2,
    TRACK_PX: 6,
    TRACK_ALPHA: 0.18,
    MARK_OVERSHOOT_PX: 3,
  },
  // A version strip shows this many squares at most, the newest ones.
  MAX_STRIP_BOXES: 8,
  SECONDS_PER_DAY: 86_400,
  NAME_PARAM: 'name',
} as const;

export const IMAGE_FILTER_KEYS = {
  NAMESPACE: 'namespace',
  APPLICATION: 'application',
  SEVERITY: 'severity',
  TAG_MOVED: 'tagMoved',
} as const;

// The tag dropdown's starting value: it filters nothing and wears no chip.
const ANY = 'Any';
export const IMAGE_FILTER_DEFAULTS = { [IMAGE_FILTER_KEYS.TAG_MOVED]: ANY };

export const IMAGE_SORT_KEYS = {
  REPOSITORY: 'repository',
  VERSIONS: 'running',
  OLDEST_TRAILS: 'behind',
  PODS: 'pods',
  VULNERABILITIES: 'vulnerabilities',
} as const;

export const IMAGES_TEXTS = {
  TITLE: MENU_LABELS.IMAGES,
  SUBTITLE: 'Every image running in the cluster, by repository and version.',
  COUNT_SUFFIX: { one: 'repository', other: 'repositories' },
  SEARCH_PLACEHOLDER: 'Search repositories',
  SEARCH_BUTTON: 'Search',
  COLUMNS: {
    REPOSITORY: 'Repository',
    HEALTH: 'Health',
    VERSIONS: 'Versions',
    OLDEST_TRAILS: 'Oldest trails',
    APPLICATIONS: 'Applications',
    VULNERABILITIES: 'Vulnerabilities',
    PODS: 'Pods',
    MEMORY: 'Memory of request',
    PULL_SECRET: 'Pull secret',
  },
  TAG_MOVED: 'Tag moved',
  FILTER: {
    BY_NAMESPACE: 'Filter by namespace',
    BY_APPLICATION: 'Filter by application',
    BY_SEVERITY: 'Filter by severity',
    BY_TAG_MOVED: 'Filter by tag',
    ANY,
    MOVED: 'Tag moved',
    NOT_MOVED: 'Tag not moved',
  },
  COLLECTING: {
    TITLE: 'Collecting the first inventory',
    DESCRIPTION:
      'The first pass over the running pods is under way. This page fills in when it ends.',
  },
  OFF: {
    TITLE: 'Image inventory is off',
    DESCRIPTION:
      'Discovery collects no image inventory while its collection interval is 0. An administrator can set one to turn it on.',
  },
  EMPTY: {
    TITLE: 'No images yet',
    DESCRIPTION: 'No running pod in the watched namespaces reported an image.',
  },
  NO_MATCH: 'No repositories match the search or filters.',
  TRUNCATED: 'The inventory reached its size limit, so some repositories are missing.',
  LOAD_FAILED: "Couldn't load the image inventory.",
  VIEW: { TO_LEDGER: 'Show as a table', TO_PACKAGES: 'Show as cards' },
  SAVE_VIEW_FAILED: "Couldn't save the view choice",
  NO_APPLICATION: 'No application',
  NEWEST: 'newest',
  RUNNING: (running: number, oldestDays?: number) =>
    oldestDays === undefined
      ? `${running} running`
      : `${running} running, oldest ${ageInDays(oldestDays)}`,
  NOT_RUNNING: 'Not running',
  PUBLIC: 'Public',
  PUBLIC_HINT: 'No pod names a pull secret for it.',
  OF_REQUEST: 'of request',
  MEMORY_TITLE: (used: string, request: string, limit?: string) =>
    `${used} used, ${request} request, ${limitText(limit)}`,
  HEALTH_LABEL: (score: number) => `Health score ${score} of 100`,
} as const;

export const IMAGE_DETAIL_TEXTS = {
  ORDER_UNKNOWN:
    'Order unknown: the tags do not share one version scheme, so versions are listed by when they were last seen.',
  LOCAL: 'Local image',
  LOCAL_TOOLTIP: 'The runtime reported a local image ID, not a registry digest.',
  NO_TAG: 'No tag',
  WORKLOADS_MORE: (count: number) => `and ${count} more`,
  WORKLOAD_REF: (namespace: string, kind: string, name: string, container: string) =>
    `${namespace}/${kind}/${name} (${container})`,
  HISTORY_COLUMNS: {
    WHEN: 'When',
    WORKLOAD: 'Workload',
    CONTAINER: 'Container',
    TAG: 'Tag',
    FROM: 'From',
    TO: 'To',
    TAG_MOVED: 'Tag moved',
  },
  HISTORY_EMPTY: {
    TITLE: 'No history yet',
    DESCRIPTION: 'No digest change recorded yet.',
  },
  VERSIONS_EMPTY: 'No version is recorded for this repository.',
  NOT_FOUND: {
    TITLE: 'Repository not found',
    DESCRIPTION:
      'It is not in the inventory: no running pod uses it any more, or its record expired.',
  },
  AMBIGUOUS: {
    TITLE: 'Several images have this name',
    DESCRIPTION: 'They come from different repositories. Open the one you want from the inventory.',
  },
  LOAD_FAILED: "Couldn't load this repository",
  COPY_LABEL: (digest: string) => `Copy digest ${digest}`,
  COPY_TOOLTIP: 'Copy the full digest',
  COPIED: 'Digest copied',
  COPY_FAILED: "Couldn't copy the digest",
  TABS: {
    VERSIONS: 'Versions',
    APPLICATIONS: 'Applications',
    VULNERABILITIES: 'Vulnerabilities',
    INSPECT: 'Inspect',
    COMPARE: 'Compare',
    HISTORY: 'History',
  },
  FACTS: {
    APPLICATIONS: 'Applications',
    AUTHORS: 'Authors',
    OLDEST_RUNNING: 'Oldest running',
    NEWEST_BUILD: 'Newest build',
    SIZE: 'Size',
    PLATFORMS: 'Platforms',
    SOURCE: 'Source',
    REVISION: 'Revision',
  },
  COPY_REFERENCE: 'Copy reference',
  REFERENCE_COPIED: 'Reference copied',
  REFERENCE_COPY_FAILED: "Couldn't copy the reference",
  OPEN_REGISTRY: 'Open in registry',
  NEWEST: 'Newest',
  BEHIND: (count: number) => `${count} behind`,
  AGE: ageInDays,
  BUILT_AGE: (age: string, size?: string) => [`${age} old`, size].filter(Boolean).join(', '),
  VERSION_COLUMNS: {
    TAG: 'Tag',
    BUILT: 'Built',
    TRAILS: 'Trails',
    RUNNING_IN: 'Running in',
    VULNERABILITIES: 'Vulnerabilities',
    CPU: 'CPU, millicores',
    MEMORY: 'Memory, MiB',
    RESTARTS: 'Restarts',
  },
  RUNNING_STATS: (pods: number, workloads: number) =>
    `${pluralize(pods, 'pod')}, ${pluralize(workloads, 'workload')}`,
  OOM_KILLS: (count: number) => `(${count} OOM)`,
  COMPARE_PICKED: 'Compare 2 versions',
  COMPARE_PICK_HINT: 'Pick two versions to compare.',
  PICK_LABEL: (version: string) => `Pick ${version} to compare`,
  USAGE_LEGEND:
    'Bars run to the limit. The fill is the median of the last day (the live use until six hours of samples), the light tick the p95 and the dark notch the request.',
  FIRST_SEEN_PREFIX: 'First seen',
  LAST_SEEN_PREFIX: 'Last seen',
  NOT_READ: 'Not read from the registry yet',
  READ_FAILED: (reason: string) => `Registry read failed: ${reason}`,
  READ_FAILURES: {
    authentication: 'authentication',
    not_found: 'not found',
    unreachable: 'unreachable',
    too_large: 'too large',
    invalid: 'invalid',
  },
  REVISION: (revision: string) => `revision ${revision}`,
  USAGE: {
    NONE: 'No live usage',
    OF_REQUEST: (request: string) => `/ ${request} request`,
    NO_REQUEST: (used: string) => `${used} used, no request`,
    // The hover text: what the fill shows, then the marks, per container.
    DETAIL: (median: boolean, fill: string, p95?: string, request?: string, limit?: string) =>
      [
        `${median ? 'Median' : 'Live'} ${fill}`,
        p95 && `p95 ${p95}`,
        request ? `request ${request}` : 'no request',
        limit ? `limit ${limit}` : 'no limit',
      ]
        .filter(Boolean)
        .join(', '),
  },
  APPS: {
    COLUMNS: { APPLICATION: 'Application', WORKLOAD: 'Workload', SECRETS: 'Pull secrets' },
    NOT_IN_APP: 'Not in an application',
    EMPTY: 'No workload pulls this image now.',
    NO_SECRET: 'No pull secret',
    LOAD_FAILED: "Couldn't load the applications",
  },
  COMPARE_PLACEHOLDER: {
    TITLE: 'Compare versions',
  },
} as const;

export const APP_IMAGES_TEXTS = {
  TITLE: 'Container images',
  DESCRIPTION: 'The image each container of this application runs.',
  COLUMNS: {
    WORKLOAD: 'Workload',
    CONTAINER: 'Container',
    TAG: 'Tag',
    DIGEST: 'Digest',
    VULNERABILITIES: 'Vulnerabilities',
    PODS: 'Pods',
  },
  INIT: 'Init',
  EMPTY: 'No container of this application is in the image inventory.',
  LOAD_FAILED: "Couldn't load the container images",
  FEATURE_NAME: MENU_LABELS.IMAGES,
} as const;

// The application detail's container table, on the Images tables' measure. Workload takes the rest.
export const APP_IMAGES_COLUMN_WIDTHS = {
  WORKLOAD: 220,
  CONTAINER: 160,
  TAG: 160,
  DIGEST: 160,
  VULNERABILITIES: 200,
  PODS: 80,
} as const;

export const REGISTRY_TEXTS = {
  TITLE: 'Private registry access',
  DESCRIPTION:
    'The pull secret the registry reader signs in with for private images. Telark reads it where it is and copies nothing.',
  NAMESPACE_LABEL: 'Secret namespace',
  NAMESPACE_PLACEHOLDER: 'Pick a namespace',
  NAME_LABEL: 'Secret name',
  NAME_PLACEHOLDER: 'regcred',
  INVALID_NAME:
    'Use up to 253 lowercase letters, digits, dots and dashes, starting and ending with a letter or digit.',
  SAVE: 'Save',
  CLEAR: 'Clear',
  SAVED: 'Registry secret saved',
  CLEARED: 'Registry secret cleared',
  SAVE_FAILED: "Couldn't save the registry secret",
  READ_ONLY:
    'Changing it needs Settings Owner or Admin, with no rule that denies Edit Image Settings.',
  ACCESS_LABEL: 'Access',
  STATES: {
    off: 'The registry reader is disabled.',
    pending: 'Checking access to the secret.',
    unset: 'No secret set. Public images are read without one.',
    granted: 'Access granted.',
    not_granted: 'Access not granted. A cluster admin grants it with the commands below.',
    not_found: 'No such secret in that namespace.',
    invalid: 'The secret is not a registry pull secret.',
    error: "Couldn't check access to the secret.",
  },
  GRANT_LABEL: 'Grant access to this secret',
  COPY: 'Copy',
  COPY_LABEL: 'Copy the commands',
  COPIED: 'Commands copied',
  COPY_FAILED: "Couldn't copy the commands",
  LOAD_FAILED: "Couldn't load the registry access",
  NAMESPACES_LOAD_FAILED: "Couldn't load the namespaces",
  FEATURE_NAME: 'Inventory settings',
  // The Role names the one secret; the RoleBinding gives it to Telark's reader.
  COMMANDS: (namespace: string, name: string, telarkNamespace: string, serviceAccount: string) =>
    [
      `kubectl create role telark-registry-read -n ${namespace} --verb=get --resource=secrets --resource-name=${name}`,
      `kubectl create rolebinding telark-registry-read -n ${namespace} --role=telark-registry-read --serviceaccount=${telarkNamespace}:${serviceAccount}`,
    ].join('\n'),
} as const;

// A Secret's name is a DNS subdomain.
export const SECRET_NAME_MAX = 253;
