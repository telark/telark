import type { ImageHealth } from './images';

// Mirrors discovery's compare answer (core/imageusage). CPU in millicores, memory and storage in bytes,
// network and IO per replica and second, timings in seconds, timestamps in unix seconds.

export type SectionsView = 'flat' | 'tabs';

export type CompareConfidence = 'none' | 'low' | 'medium' | 'high';
export type CompareOutcome = 'higher' | 'lower' | 'same' | 'insufficient' | 'none';
export type CompareMetric = 'memory' | 'cpu' | 'restarts';

// A verdict says "observed with", never "caused by"; a and b are the two medians (per pod-day for restarts).
export interface CompareVerdict {
  metric: CompareMetric;
  outcome: CompareOutcome;
  confidence: CompareConfidence;
  changePercent: number;
  a: number;
  b: number;
  reasons: string[];
}

export interface CompareCandidate {
  namespace: string;
  kind: string;
  name: string;
  container: string;
}

export interface UsageMetric {
  median: number;
  p95: number;
  max: number;
  request: number;
  limit: number;
}

export interface UsagePoint {
  t: number;
  cpu: number;
  cpuP95: number;
  memory: number;
  memoryP95: number;
  pods: number;
}

export interface CompareNetwork {
  reported: boolean;
  hostNetwork: boolean;
  rxBytes: number;
  txBytes: number;
  rxPackets: number;
  txPackets: number;
  errors: number;
  drops: number;
  // Received over sent bytes; 0 when nothing was sent.
  ratio: number;
}

export interface CompareStorage {
  reported: boolean;
  ephemeral: number;
  volumes: number;
  // MiB per hour.
  ephemeralGrowth: number;
  ioReported: boolean;
  readIops: number;
  writeIops: number;
}

export interface CompareSide {
  workloads: number;
  hours: number;
  podDays: number;
  pods: number;
  cpu: UsageMetric;
  memory: UsageMetric;
  restarts: number;
  oomKills: number;
  restartsPerPodDay: number;
  oomKillsPerPodDay: number;
  from: number;
  to: number;
  hourly: UsagePoint[];
  daily: UsagePoint[];
  network: CompareNetwork;
  storage: CompareStorage;
  throttling: { reported: boolean; ratio: number };
  // Slope in MiB per hour.
  memoryTrend: { slope: number; likelyLeak: boolean; pageCache: number };
  startup: {
    count: number;
    startedP50: number;
    startedP95: number;
    readyP50: number;
    readyP95: number;
  };
  pulls: { count: number; p50: number; imageBytes: number };
  probes: { failures: number; perPodHour: number };
  stalled: boolean;
  // From the p95 plus headroom; absent before a day of hours.
  rightSizing?: {
    cpuRequest: number;
    cpuLimit: number;
    memoryRequest: number;
    memoryLimit: number;
    idleCores: number;
    idleGiB: number;
  };
  health?: ImageHealth;
}

// tier: 0 no data, 1 before and after, 2 side by side, 3 across workloads (data only, no verdict).
export interface ImageComparison {
  repository: string;
  a: string;
  b: string;
  enabled: boolean;
  sampledAt: number;
  metricsAvailable: boolean;
  kubeletAvailable: boolean;
  capped: boolean;
  tier: number;
  aligned: string;
  workload: CompareCandidate | null;
  rollout: { hours: number; stalled: boolean; rollbacks: number } | null;
  candidates: CompareCandidate[];
  sides: { a: CompareSide; b: CompareSide };
  verdicts: CompareVerdict[];
}
