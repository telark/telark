import type {
  DigestEvent,
  ImageInventory,
  ImageRepository,
  ImageVersion,
  RepositorySummary,
  WorkloadRef,
} from '../../features/images/models/images';
import { createFactory } from '../factory';

// 2026-01-15T10:00:00Z in unix seconds.
export const IMAGES_NOW_S = 1_768_471_200;

export const digestOf = (sequence: number): string =>
  `sha256:${sequence.toString(16).padStart(12, '0').padEnd(64, 'f')}`;

export const buildRepositorySummary = createFactory<RepositorySummary>((sequence) => ({
  repository: `registry.example.com/team/service-${sequence}`,
  versions: 1,
  workloads: 1,
  pods: 2,
  namespaces: ['payments'],
  tags: ['1.0.0'],
  restarts: 0,
  oomKills: 0,
  tagMoved: false,
  local: false,
  lastChangedAt: IMAGES_NOW_S,
  lastSeen: IMAGES_NOW_S,
}));

export const buildImageInventory = (
  repositories: RepositorySummary[],
  overrides: Partial<ImageInventory> = {},
): ImageInventory => ({
  enabled: true,
  collectedAt: IMAGES_NOW_S,
  complete: true,
  truncated: false,
  unresolved: 0,
  repositories,
  ...overrides,
});

export const buildWorkloadRef = createFactory<WorkloadRef>((sequence) => ({
  namespace: 'payments',
  kind: 'deployment',
  name: `checkout-${sequence}`,
  container: 'app',
  init: false,
}));

export const buildImageVersion = createFactory<ImageVersion>((sequence) => {
  const workload = buildWorkloadRef();
  return {
    digest: digestOf(sequence),
    local: false,
    tags: [`1.${sequence}.0`],
    tagMoved: false,
    firstSeen: IMAGES_NOW_S - 86_400,
    lastSeen: IMAGES_NOW_S,
    pods: 2,
    restarts: 0,
    oomKills: 0,
    workloads: [workload],
    workloadsTotal: 1,
    running: true,
  };
});

export const buildDigestEvent = createFactory<DigestEvent>((sequence) => ({
  at: IMAGES_NOW_S - sequence * 60,
  namespace: 'payments',
  kind: 'deployment',
  name: 'checkout',
  container: 'app',
  tag: '1.0.0',
  from: digestOf(sequence),
  to: digestOf(sequence + 1000),
  tagMoved: false,
}));

export const buildImageRepository = (
  overrides: Partial<ImageRepository> = {},
): ImageRepository => ({
  repository: 'registry.example.com/team/checkout',
  orderKnown: true,
  collectedAt: IMAGES_NOW_S,
  versions: [buildImageVersion()],
  history: [],
  ...overrides,
});
