import type {
  ApplicationContainer,
  ApplicationImages,
  DigestEvent,
  ImageInventory,
  ImageRepository,
  ImageVersion,
  RegistryAccess,
  RegistryMeta,
  RepositorySummary,
  VersionUsage,
  WorkloadPull,
  WorkloadRef,
} from '../../features/images/models/images';
import type {
  ScanCounts,
  ScanFinding,
  ScanSummary,
  ScanTotals,
} from '../../features/images/models/scan';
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
  running: 1,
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
  registryUrl: 'https://registry.example.com/team/checkout',
  orderKnown: true,
  collectedAt: IMAGES_NOW_S,
  versions: [buildImageVersion()],
  history: [],
  pulls: [],
  ...overrides,
});

export const buildRegistryMeta = (overrides: Partial<RegistryMeta> = {}): RegistryMeta => ({
  state: 'ok',
  checkedAt: IMAGES_NOW_S,
  created: IMAGES_NOW_S - 2 * 86_400,
  sizeBytes: 61_400_000,
  os: 'linux',
  arch: 'amd64',
  source: 'https://git.example.com/team/checkout',
  revision: '3f9c2ab1d4e5f60718293a4b5c6d7e8f90a1b2c3',
  ...overrides,
});

// 118m of a 250m request under a 500m limit; 231 MiB of 256 MiB, no memory limit.
export const buildVersionUsage = (overrides: Partial<VersionUsage> = {}): VersionUsage => ({
  containers: 3,
  used: { cpuMillis: 118, memoryBytes: 231 * 1024 * 1024 },
  requests: { cpuMillis: 250, memoryBytes: 256 * 1024 * 1024 },
  limits: { cpuMillis: 500, memoryBytes: 0 },
  ...overrides,
});

export const buildWorkloadPull = createFactory<WorkloadPull>((sequence) => ({
  namespace: 'payments',
  kind: 'deployment',
  name: `checkout-${sequence}`,
  secrets: ['regcred'],
}));

export const buildApplicationContainer = createFactory<ApplicationContainer>((sequence) => ({
  namespace: 'payments',
  kind: 'deployment',
  name: `checkout-${sequence}`,
  container: 'app',
  init: false,
  image: 'registry.example.com/team/checkout:1.0.0',
  repository: 'registry.example.com/team/checkout',
  tag: '1.0.0',
  digest: digestOf(sequence),
  pods: 2,
  restarts: 0,
  oomKills: 0,
}));

export const buildApplicationImages = (
  containers: ApplicationContainer[],
  application = 'storefront',
): ApplicationImages => ({ application, collectedAt: IMAGES_NOW_S, containers });

export const buildRegistryAccess = (overrides: Partial<RegistryAccess> = {}): RegistryAccess => ({
  state: 'unset',
  namespace: 'telark',
  serviceAccount: 'telark-registry-reader',
  ...overrides,
});

export const buildScanCounts = (overrides: Partial<ScanCounts> = {}): ScanCounts => ({
  critical: 0,
  high: 0,
  medium: 0,
  low: 0,
  unknown: 0,
  ...overrides,
});

export const buildScanTotals = (
  counts: Partial<ScanCounts> = {},
  fixable: Partial<ScanCounts> = {},
): ScanTotals => ({
  total: Object.values(counts).reduce((sum, count) => sum + count, 0),
  counts: buildScanCounts(counts),
  fixable: buildScanCounts(fixable),
  new: buildScanCounts(),
});

export const buildScanSummary = (overrides: Partial<ScanSummary> = {}): ScanSummary => ({
  repository: 'registry.example.com/team/checkout',
  state: 'scanned',
  firstScannedAt: IMAGES_NOW_S - 86_400,
  scannedAt: IMAGES_NOW_S,
  findings: buildScanTotals({ critical: 1, high: 2 }, { critical: 1 }),
  ...overrides,
});

export const buildScanFinding = createFactory<ScanFinding>((sequence) => ({
  id: `CVE-2026-${1000 + sequence}`,
  package: `lib-${sequence}`,
  version: '1.0.0',
  severity: 'HIGH',
  firstSeenAt: IMAGES_NOW_S - 86_400,
}));
