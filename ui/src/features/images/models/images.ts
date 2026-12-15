import type { ScanningStatus, ScanRollup, ScanSummary } from './scan';

// Mirrors discovery's image records (internal/data/images). Timestamps are unix seconds.

export interface WorkloadRef {
  namespace: string;
  kind: string;
  name: string;
  container: string;
  init: boolean;
}

// An application that owns a workload running the image.
export interface ImageAppRef {
  name: string;
  displayName: string;
}

// FEAT-14d's score: 0 to 100, its reasons worst first; absent until enough samples.
export interface ImageHealth {
  score: number;
  reasons: string[];
  at: number;
  // A version's day, per replica: the median of the hourly averages and the p95 of the hourly p95s.
  cpu?: UsageSpread;
  memory?: UsageSpread;
}

// CPU in millicores, memory in bytes.
export interface UsageSpread {
  median: number;
  p95: number;
}

export interface RepositorySummary {
  repository: string;
  versions: number;
  workloads: number;
  pods: number;
  namespaces: string[];
  tags: string[];
  restarts: number;
  oomKills: number;
  tagMoved: boolean;
  local: boolean;
  lastChangedAt: number;
  lastSeen: number;
  // Capped at 20; applicationsTotal counts them all.
  applications?: ImageAppRef[];
  applicationsTotal?: number;
  health?: ImageHealth;
  running: number;
  // Only when the tags order the versions: the newest running tag, and from the newest running
  // version to the oldest, whether each runs (its length less one is how many the oldest trails).
  newestTag?: string;
  lineup?: boolean[];
  // The oldest running version's build, or its first seen until the registry is read.
  oldestSince?: number;
  // Absent: no metrics.
  usage?: VersionUsage;
  // Names only, never contents.
  pullSecrets?: string[];
  registryUrl?: string;
  scan?: ScanRollup;
}

export interface ImageInventory {
  enabled: boolean;
  // 0 until the first collection pass.
  collectedAt: number;
  complete: boolean;
  truncated: boolean;
  unresolved: number;
  repositories: RepositorySummary[];
  scanning?: ScanningStatus;
}

export type RegistryState =
  'ok' | 'authentication' | 'not_found' | 'unreachable' | 'too_large' | 'invalid';

// What the registry reader read of one version; State says why the rest is empty.
export interface RegistryMeta {
  state: RegistryState;
  checkedAt: number;
  created?: number;
  sizeBytes?: number;
  os?: string;
  arch?: string;
  // https only, sanitized by discovery.
  source?: string;
  revision?: string;
  authors?: string;
}

// Per-container averages; 0 means not set.
export interface ResourceAmounts {
  cpuMillis: number;
  memoryBytes: number;
}

// Live usage at the last pass, from metrics-server.
export interface VersionUsage {
  containers: number;
  used: ResourceAmounts;
  requests: ResourceAmounts;
  limits: ResourceAmounts;
}

export interface ImageVersion {
  digest: string;
  local: boolean;
  tags: string[];
  tagMoved: boolean;
  firstSeen: number;
  lastSeen: number;
  pods: number;
  restarts: number;
  oomKills: number;
  workloads: WorkloadRef[];
  workloadsTotal: number;
  running: boolean;
  // Absent: not read from the registry yet.
  registry?: RegistryMeta;
  // Only when the order is known: how many newer versions it trails, from the newest running.
  behind?: number;
  // Absent: no metrics.
  usage?: VersionUsage;
  // Absent: pending, or no scanner.
  scan?: ScanSummary;
  // Absent until the version has six hours of usage samples.
  health?: ImageHealth;
  // Capped at 20; applicationsTotal counts them all.
  applications?: ImageAppRef[];
  applicationsTotal?: number;
}

export interface DigestEvent {
  at: number;
  namespace: string;
  kind: string;
  name: string;
  container: string;
  tag: string;
  from: string;
  to: string;
  tagMoved: boolean;
}

// The pull secret names of one workload, never their contents.
export interface WorkloadPull {
  namespace: string;
  kind: string;
  name: string;
  secrets: string[];
}

export interface ImageRepository {
  repository: string;
  // The registry's web page, derived from the name.
  registryUrl: string;
  // True only when every version's tag parses with one flavor: then versions come newest first.
  orderKnown: boolean;
  collectedAt: number;
  versions: ImageVersion[];
  history: DigestEvent[];
  pulls: WorkloadPull[];
  scanning?: ScanningStatus;
  health?: ImageHealth;
  // As on the list row.
  applications?: ImageAppRef[];
  applicationsTotal?: number;
  oldestSince?: number;
  lineup?: boolean[];
}

export interface ApplicationContainer {
  namespace: string;
  kind: string;
  name: string;
  container: string;
  init: boolean;
  image: string;
  repository: string;
  tag: string;
  digest: string;
  pods: number;
  restarts: number;
  oomKills: number;
  pullSecrets?: string[];
  scan?: ScanSummary;
}

export interface ApplicationImages {
  application: string;
  collectedAt: number;
  containers: ApplicationContainer[];
  scanning?: ScanningStatus;
}

export type RegistryAccessState =
  'off' | 'pending' | 'unset' | 'granted' | 'not_granted' | 'not_found' | 'invalid' | 'error';

export interface SecretRef {
  namespace: string;
  name: string;
}

export interface RegistryAccess {
  state: RegistryAccessState;
  secret?: SecretRef;
  checkedAt?: number;
  // Telark's namespace and its registry reader's ServiceAccount.
  namespace: string;
  serviceAccount: string;
}

// What a link to an image's page carries in the history entry.
export interface ImageDetailsState {
  repository: string;
}

// The repository a name stands for: null when no image, or more than one, has it.
export interface NamedRepository {
  repository: ImageRepository | null;
  matches: number;
}

export type ImagesView = 'packages' | 'ledger';
