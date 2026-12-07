// Mirrors discovery's image records (internal/data/images). Timestamps are unix seconds.

export interface WorkloadRef {
  namespace: string;
  kind: string;
  name: string;
  container: string;
  init: boolean;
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
}

export interface ImageInventory {
  enabled: boolean;
  // 0 until the first collection pass.
  collectedAt: number;
  complete: boolean;
  truncated: boolean;
  unresolved: number;
  repositories: RepositorySummary[];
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

export interface ImageRepository {
  repository: string;
  // True only when every version's tag parses with one flavor: then versions come newest first.
  orderKnown: boolean;
  collectedAt: number;
  versions: ImageVersion[];
  history: DigestEvent[];
}
