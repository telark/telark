import { MENU_LABELS } from '../../../constants';
import type { RequiredPermission } from '../../../interfaces/shared';

// Here until the permission engine lists it with the other ACTION_PERMISSIONS.
export const IMAGES_PERMISSIONS: { VIEW: RequiredPermission } = {
  VIEW: { scope: 'images', level: 'ReadOnly' },
};

export const IMAGES_CONFIG = {
  // Discovery collects every 5 minutes by default; a minute keeps a new pass under a minute old.
  POLL_MS: 60_000,
  PAGE_SIZE: 20,
  PAGE_SIZE_OPTIONS: [20, 50, 100],
  // A sha256 or sha512 hex value, cut to this many characters for display.
  SHORT_DIGEST_CHARS: 12,
  MAX_LIST_TAGS: 3,
  MAX_VERSION_TAGS: 4,
  // The Versions table's Workloads cell, its first workload and "+N" pill, never gets narrower:
  // VERSION_COLUMN_WIDTHS.WORKLOADS less the cell padding.
  WORKLOAD_CELL_MIN_PX: 136,
  // Measured at 1440px with the sidebar open (1084px): every column fits there, and the last
  // optional ones drop out below it. Restarts and OOM kills wrap their header to two lines.
  VERSION_COLUMN_WIDTHS: {
    TAGS: 176,
    DIGEST: 128,
    LAST_SEEN: 160,
    FIRST_SEEN: 160,
    PODS: 64,
    RESTARTS: 120,
    OOM_KILLS: 120,
    WORKLOADS: 152,
  },
  // The History table's, on the same measure. Workload has no width and takes the rest.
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
  REPOSITORY_MIN_PX: 220,
  // Lowest priority last: dropped first when the table runs out of room.
  COLUMN_WIDTHS: {
    REPOSITORY: 260,
    VERSIONS: 96,
    TAGS: 220,
    WORKLOADS: 112,
    PODS: 80,
    NAMESPACES: 200,
    RESTARTS: 150,
    OOM_KILLS: 160,
    TAG_MOVED: 120,
    LAST_CHANGE: 200,
  },
  NAME_PARAM: 'name',
} as const;

export const IMAGE_FILTER_KEYS = {
  NAMESPACE: 'namespace',
  TAG_MOVED: 'tagMoved',
} as const;

// The tag dropdown's starting value: it filters nothing and wears no chip.
const ANY = 'Any';
export const IMAGE_FILTER_DEFAULTS = { [IMAGE_FILTER_KEYS.TAG_MOVED]: ANY };

export const IMAGE_SORT_KEYS = {
  REPOSITORY: 'repository',
  VERSIONS: 'versions',
  WORKLOADS: 'workloads',
  PODS: 'pods',
  RESTARTS: 'restarts',
  OOM_KILLS: 'oomKills',
  TAG_MOVED: 'tagMoved',
  LAST_CHANGE: 'lastChangedAt',
} as const;

const CURRENT_PODS = '(current pods)';

export const IMAGES_TEXTS = {
  TITLE: MENU_LABELS.IMAGES,
  SUBTITLE: 'Every image running in the cluster, by repository and version.',
  COUNT_SUFFIX: { one: 'repository', other: 'repositories' },
  SEARCH_PLACEHOLDER: 'Search repositories',
  SEARCH_BUTTON: 'Search',
  COLUMNS: {
    REPOSITORY: 'Repository',
    VERSIONS: 'Versions',
    TAGS: 'Tags',
    WORKLOADS: 'Workloads',
    PODS: 'Pods',
    NAMESPACES: 'Namespaces',
    RESTARTS: `Restarts ${CURRENT_PODS}`,
    OOM_KILLS: `OOM kills ${CURRENT_PODS}`,
    TAG_MOVED: 'Tag moved',
    LAST_CHANGE: 'Last change',
  },
  TAG_MOVED: 'Tag moved',
  FILTER: {
    BY_NAMESPACE: 'Filter by namespace',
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
} as const;

export const IMAGE_DETAIL_TEXTS = {
  SUBTITLE: 'Every version of this repository seen in the cluster, and its digest changes.',
  VERSIONS_TITLE: 'Versions',
  ORDER_UNKNOWN:
    'Order unknown: the tags do not share one version scheme, so versions are listed by when they were last seen.',
  COLUMNS: {
    TAGS: 'Tags',
    DIGEST: 'Digest',
    LAST_SEEN: 'Last seen',
    FIRST_SEEN: 'First seen',
    PODS: 'Pods',
    RESTARTS: `Restarts ${CURRENT_PODS}`,
    OOM_KILLS: `OOM kills ${CURRENT_PODS}`,
    WORKLOADS: 'Workloads',
  },
  RUNNING: 'Running',
  LOCAL: 'Local image',
  LOCAL_TOOLTIP: 'The runtime reported a local image ID, not a registry digest.',
  NO_TAG: 'No tag',
  WORKLOADS_MORE: (count: number) => `and ${count} more`,
  WORKLOAD_REF: (namespace: string, kind: string, name: string, container: string) =>
    `${namespace}/${kind}/${name} (${container})`,
  HISTORY_TITLE: 'History',
  HISTORY_COLUMNS: {
    WHEN: 'When',
    WORKLOAD: 'Workload',
    CONTAINER: 'Container',
    TAG: 'Tag',
    FROM: 'From',
    TO: 'To',
    TAG_MOVED: 'Tag moved',
  },
  HISTORY_EMPTY: 'No digest change recorded yet.',
  VERSIONS_EMPTY: 'No version is recorded for this repository.',
  NOT_FOUND: {
    TITLE: 'Repository not found',
    DESCRIPTION:
      'It is not in the inventory: no running pod uses it any more, or its record expired.',
  },
  LOAD_FAILED: "Couldn't load this repository",
  COPY_LABEL: (digest: string) => `Copy digest ${digest}`,
  COPY_TOOLTIP: 'Copy the full digest',
  COPIED: 'Digest copied',
  COPY_FAILED: "Couldn't copy the digest",
} as const;
