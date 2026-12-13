import type {
  CompareSide,
  CompareVerdict,
  ImageComparison,
  UsagePoint,
} from '../../features/images/models/compare';
import { digestOf, IMAGES_NOW_S } from './images';

const HOUR_S = 3_600;
const MIB = 1_048_576;

// Hourly points of one side, from the given hour back, at the memory and CPU given.
const usagePoints = (
  hours: number,
  endHour: number,
  memoryMiB: number,
  cpu: number,
): UsagePoint[] =>
  Array.from({ length: hours }, (_, i) => ({
    t: IMAGES_NOW_S + (endHour - hours + i) * HOUR_S,
    cpu,
    cpuP95: cpu,
    memory: memoryMiB * MIB,
    memoryP95: memoryMiB * MIB,
    pods: 3,
  }));

// A day of one replica set at 182 MiB and 112m, every kubelet reading present.
export const buildCompareSide = (overrides: Partial<CompareSide> = {}): CompareSide => ({
  workloads: 1,
  hours: 24,
  podDays: 3,
  pods: 3,
  cpu: { median: 112, p95: 240, max: 260, request: 250, limit: 500 },
  memory: {
    median: 182 * MIB,
    p95: 214 * MIB,
    max: 230 * MIB,
    request: 256 * MIB,
    limit: 320 * MIB,
  },
  restarts: 0,
  oomKills: 0,
  restartsPerPodDay: 0,
  oomKillsPerPodDay: 0,
  from: IMAGES_NOW_S - 48 * HOUR_S,
  to: IMAGES_NOW_S - 24 * HOUR_S,
  hourly: usagePoints(24, -24, 182, 112),
  daily: [],
  network: {
    reported: true,
    hostNetwork: false,
    rxBytes: 2_048,
    txBytes: 1_024,
    rxPackets: 10,
    txPackets: 5,
    errors: 0,
    drops: 0,
    ratio: 2,
  },
  storage: {
    reported: true,
    ephemeral: 2 * MIB,
    volumes: 0,
    ephemeralGrowth: 0,
    ioReported: true,
    readIops: 2,
    writeIops: 1,
  },
  throttling: { reported: true, ratio: 0.02 },
  memoryTrend: { slope: 0, likelyLeak: false, pageCache: 4 * MIB },
  startup: { count: 3, startedP50: 4, startedP95: 6, readyP50: 9, readyP95: 12 },
  pulls: { count: 3, p50: 2.5, imageBytes: 61_400_000 },
  probes: { failures: 0, perPodHour: 0 },
  stalled: false,
  rightSizing: {
    cpuRequest: 290,
    cpuLimit: 360,
    memoryRequest: 257 * MIB,
    memoryLimit: 321 * MIB,
    idleCores: 0,
    idleGiB: 0,
  },
  ...overrides,
});

export const buildVerdict = (overrides: Partial<CompareVerdict> = {}): CompareVerdict => ({
  metric: 'memory',
  outcome: 'same',
  confidence: 'high',
  changePercent: 0,
  a: 182 * MIB,
  b: 182 * MIB,
  reasons: [],
  ...overrides,
});

export const buildImageComparison = (
  overrides: Partial<ImageComparison> = {},
): ImageComparison => ({
  repository: 'registry.example.com/team/checkout',
  a: digestOf(2),
  b: digestOf(1),
  enabled: true,
  sampledAt: IMAGES_NOW_S,
  metricsAvailable: true,
  kubeletAvailable: true,
  capped: false,
  tier: 1,
  aligned: 'day',
  workload: { namespace: 'payments', kind: 'deployment', name: 'checkout', container: 'app' },
  rollout: { hours: 0, stalled: false, rollbacks: 0 },
  candidates: [{ namespace: 'payments', kind: 'deployment', name: 'checkout', container: 'app' }],
  sides: {
    a: buildCompareSide(),
    b: buildCompareSide({
      from: IMAGES_NOW_S - 24 * HOUR_S,
      to: IMAGES_NOW_S,
      hourly: usagePoints(24, 0, 182, 112),
    }),
  },
  verdicts: [
    buildVerdict(),
    buildVerdict({
      metric: 'cpu',
      confidence: 'medium',
      a: 112,
      b: 112,
      reasons: ['no_traffic_signal'],
    }),
    buildVerdict({ metric: 'restarts', a: 0, b: 0 }),
  ],
  ...overrides,
});
