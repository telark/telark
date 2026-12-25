import { format } from 'date-fns';
import { DEFAULT_COLORS, TIME_FORMATS } from '../../../constants';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../constants/compare';
import { IMAGES_CONFIG } from '../constants/images';
import type { ImageHealth, ImageVersion } from '../models/images';
import type {
  CompareCandidate,
  CompareSide,
  CompareVerdict,
  ImageComparison,
} from '../models/compare';
import { formatCpu, formatMemory, shortDigest } from './images';

export type Trend = 'worse' | 'better' | 'same';

export interface MirrorRow {
  key: string;
  label: string;
  a: string;
  b: string;
  delta: string;
  trend: Trend;
}

export interface VersionRow {
  key: string;
  label: string;
  value: string;
}

export interface RowGroup<Row> {
  key: string;
  label: string;
  rows: Row[];
}

export type MirrorGroup = RowGroup<MirrorRow>;

export interface VerdictSummary {
  pill: string;
  accent?: string;
  sentence: string;
  context: string;
}

export interface ChartDatum {
  t: Date;
  value: number;
  series: string;
}

// One version alone has no b.
export interface ChartLabels {
  a: string;
  b?: string;
}

export interface ChartMarks {
  request: number;
  limit: number;
  rollout?: Date;
}

// up: a rise reads as worse; none: neither direction is better.
type Bad = 'up' | 'none';

interface RowSpec {
  key: string;
  label: string;
  bad: Bad;
  // A share (0-1) whose change reads in points, not in percent.
  share?: boolean;
  read: (side: CompareSide) => number | null;
  show: (value: number, side: CompareSide) => string;
  missing?: (side: CompareSide) => string;
}

// The query discovery reads; without b it reads a alone, and the workload goes only when one is chosen.
export const compareQuery = (
  repository: string,
  a: string,
  b: string,
  workload: string,
): string => {
  const params = new URLSearchParams({ name: repository, [CC.A_PARAM]: a });
  if (b) params.set(CC.B_PARAM, b);
  if (workload) params.set(CC.WORKLOAD_PARAM, workload);
  return params.toString();
};

export const versionLabel = (version: Pick<ImageVersion, 'tags' | 'digest'>): string =>
  version.tags[0] ?? shortDigest(version.digest);

const candidateRef = (c: CompareCandidate): string =>
  `${c.namespace}/${c.kind}/${c.name}/${c.container}`;

export interface VersionPair {
  a: number;
  b: number;
}

// Indexes into the versions, newest first: their own order when it is known, else the order they appeared in.
const newestFirst = (versions: ImageVersion[], orderKnown: boolean): number[] => {
  const indexes = versions.map((_, index) => index);
  if (orderKnown) return indexes;
  return indexes.sort((x, y) => versions[y].firstSeen - versions[x].firstSeen);
};

// The newest version is the after one, and the one before it the before one.
export const defaultPair = (versions: ImageVersion[], orderKnown: boolean): VersionPair | null => {
  if (versions.length < 2) return null;
  const [b, a] = newestFirst(versions, orderKnown);
  return { a, b };
};

// The picked versions as a pair of indexes into all of them, the newer one after; null until two
// are picked.
export const pickedPair = (
  versions: ImageVersion[],
  digests: string[],
  orderKnown: boolean,
): VersionPair | null => {
  const indexes = versions.flatMap((version, index) =>
    digests.includes(version.digest) ? [index] : [],
  );
  const pair = defaultPair(
    indexes.map((index) => versions[index]),
    orderKnown,
  );
  return pair ? { a: indexes[pair.a], b: indexes[pair.b] } : null;
};

// The newest running version, or the newest when none runs.
export const defaultVersion = (versions: ImageVersion[], orderKnown: boolean): number => {
  const order = newestFirst(versions, orderKnown);
  return order.find((index) => versions[index].running) ?? order[0];
};

export const versionOptions = (versions: ImageVersion[], other?: number) =>
  versions.map((version, index) => ({
    value: index,
    label: `${versionLabel(version)} · ${shortDigest(version.digest)}`,
    disabled: index === other,
  }));

export const workloadOptions = (candidates: CompareCandidate[]) =>
  candidates.map((c) => ({ value: candidateRef(c), label: candidateRef(c) }));

// The workload the user chose, or the one discovery picked when none was.
export const chosenWorkload = (chosen: string, comparison: ImageComparison | null): string => {
  if (chosen) return chosen;
  return comparison?.workload ? candidateRef(comparison.workload) : '';
};

export const sideCaption = (role: string, side: CompareSide): string =>
  CT.CAPTION(role, CT.WORKLOADS(side.workloads), CT.HOUR_COUNT(side.hours));

export const spanCaption = (side: CompareSide): string =>
  CT.SPAN(CT.WORKLOADS(side.workloads), CT.HOUR_COUNT(side.hours));

export const formatBytes = (bytes: number): string => {
  let value = bytes;
  let unit = 0;
  while (value >= CC.KIB && unit < CT.UNITS.BYTES.length - 1) {
    value /= CC.KIB;
    unit += 1;
  }
  return `${unit === 0 ? value : value.toFixed(CC.RATE_DIGITS)} ${CT.UNITS.BYTES[unit]}`;
};

const fixed = (value: number, digits: number = CC.RATE_DIGITS): string => value.toFixed(digits);
const percentOf = (share: number): number => Math.round(share * IMAGES_CONFIG.PERCENT);
const seconds = (value: number): string => CT.UNITS.SECONDS(fixed(value));

const trendOf = (change: number, bad: Bad): Trend => {
  if (bad === 'none' || Math.abs(change) < CC.MIN_CHANGE_PCT) return 'same';
  return change > 0 ? 'worse' : 'better';
};

// A measured zero has no percent change, so the change reads in the row's own unit (0m to 1m is +1m).
const fromZero = (
  spec: RowSpec,
  b: number,
  side: CompareSide,
): Pick<MirrorRow, 'delta' | 'trend'> => {
  const shown = spec.show(b, side);
  return {
    delta: b > 0 ? CT.UNITS.PLUS(shown) : shown,
    trend: trendOf(Math.sign(b) * IMAGES_CONFIG.PERCENT, spec.bad),
  };
};

const deltaOf = (
  spec: RowSpec,
  a: number | null,
  b: number | null,
  side: CompareSide,
): Pick<MirrorRow, 'delta' | 'trend'> => {
  if (a === null || b === null) return { delta: CT.MISSING, trend: 'same' };
  if (spec.share) {
    const points = percentOf(b - a);
    return { delta: CT.UNITS.POINTS(points), trend: trendOf(points, spec.bad) };
  }
  if (a === 0) {
    return b === 0 ? { delta: CT.UNITS.CHANGE(0), trend: 'same' } : fromZero(spec, b, side);
  }
  const change = Math.round(((b - a) / a) * IMAGES_CONFIG.PERCENT);
  return { delta: CT.UNITS.CHANGE(change), trend: trendOf(change, spec.bad) };
};

const cell = (spec: RowSpec, side: CompareSide, value: number | null): string => {
  if (value !== null) return spec.show(value, side);
  return spec.missing ? spec.missing(side) : CT.MISSING;
};

const rowOf = (spec: RowSpec, a: CompareSide, b: CompareSide): MirrorRow => {
  const va = spec.read(a);
  const vb = spec.read(b);
  return {
    key: spec.key,
    label: spec.label,
    a: cell(spec, a, va),
    b: cell(spec, b, vb),
    ...deltaOf(spec, va, vb, b),
  };
};

const R = CT.ROWS;

const COMPUTE: RowSpec[] = [
  { key: 'cpu-median', label: R.CPU_MEDIAN, bad: 'up', read: (s) => s.cpu.median, show: formatCpu },
  { key: 'cpu-p95', label: R.CPU_P95, bad: 'up', read: (s) => s.cpu.p95, show: formatCpu },
  {
    key: 'memory-median',
    label: R.MEMORY_MEDIAN,
    bad: 'up',
    read: (s) => s.memory.median,
    show: formatMemory,
  },
  {
    key: 'memory-p95',
    label: R.MEMORY_P95,
    bad: 'up',
    read: (s) => s.memory.p95,
    show: formatMemory,
  },
  {
    key: 'memory-of-limit',
    label: R.MEMORY_OF_LIMIT,
    bad: 'up',
    share: true,
    read: (s) => (s.memory.limit > 0 ? s.memory.p95 / s.memory.limit : null),
    show: (v) => CT.UNITS.PERCENT(percentOf(v)),
  },
  {
    key: 'restarts',
    label: R.RESTARTS,
    bad: 'up',
    read: (s) => s.restartsPerPodDay,
    show: (v) => fixed(v),
  },
  {
    key: 'oom',
    label: R.OOM_KILLS,
    bad: 'up',
    read: (s) => s.oomKillsPerPodDay,
    show: (v) => fixed(v),
  },
  {
    key: 'throttled',
    label: R.THROTTLED,
    bad: 'up',
    share: true,
    read: (s) => (s.throttling.reported ? s.throttling.ratio : null),
    show: (v) => CT.UNITS.PERCENT(percentOf(v)),
    missing: () => CT.NO_CPU_LIMIT,
  },
  {
    key: 'memory-trend',
    label: R.MEMORY_TREND,
    bad: 'none',
    read: (s) => s.memoryTrend.slope,
    show: (v, s) =>
      s.memoryTrend.likelyLeak ? CT.UNITS.LEAK(fixed(v)) : CT.UNITS.MIB_HOUR(fixed(v)),
  },
  {
    key: 'page-cache',
    label: R.PAGE_CACHE,
    bad: 'none',
    read: (s) => s.memoryTrend.pageCache,
    show: formatBytes,
  },
];

const network = (read: (n: CompareSide['network']) => number) => (s: CompareSide) =>
  s.network.reported ? read(s.network) : null;
const networkMissing = (s: CompareSide): string =>
  s.network.hostNetwork ? CT.HOST_NETWORK : CT.NOT_REPORTED;
const rate = (v: number): string => CT.UNITS.RATE(fixed(v));
const byteRate = (v: number): string => CT.UNITS.RATE(formatBytes(v));

const NETWORK: RowSpec[] = [
  {
    key: 'rx',
    label: R.RX,
    bad: 'none',
    read: network((n) => n.rxBytes),
    show: byteRate,
    missing: networkMissing,
  },
  {
    key: 'tx',
    label: R.TX,
    bad: 'none',
    read: network((n) => n.txBytes),
    show: byteRate,
    missing: networkMissing,
  },
  {
    key: 'rx-packets',
    label: R.RX_PACKETS,
    bad: 'none',
    read: network((n) => n.rxPackets),
    show: rate,
    missing: networkMissing,
  },
  {
    key: 'tx-packets',
    label: R.TX_PACKETS,
    bad: 'none',
    read: network((n) => n.txPackets),
    show: rate,
    missing: networkMissing,
  },
  {
    key: 'ratio',
    label: R.RATIO,
    bad: 'none',
    read: network((n) => n.ratio),
    show: (v) => fixed(v, CC.RATIO_DIGITS),
    missing: networkMissing,
  },
  {
    key: 'net-errors',
    label: R.NET_ERRORS,
    bad: 'up',
    read: network((n) => n.errors + n.drops),
    show: rate,
    missing: networkMissing,
  },
];

const stored = (read: (s: CompareSide['storage']) => number) => (s: CompareSide) =>
  s.storage.reported ? read(s.storage) : null;
const io = (read: (s: CompareSide['storage']) => number) => (s: CompareSide) =>
  s.storage.ioReported ? read(s.storage) : null;
const notReported = (): string => CT.NOT_REPORTED;
const notFromRuntime = (): string => CT.NOT_REPORTED_RUNTIME;

const STORAGE: RowSpec[] = [
  {
    key: 'ephemeral',
    label: R.EPHEMERAL,
    bad: 'up',
    read: stored((s) => s.ephemeral),
    show: formatBytes,
    missing: notReported,
  },
  {
    key: 'volumes',
    label: R.VOLUMES,
    bad: 'up',
    read: stored((s) => s.volumes),
    show: formatBytes,
    missing: notReported,
  },
  {
    key: 'ephemeral-growth',
    label: R.EPHEMERAL_GROWTH,
    bad: 'up',
    read: stored((s) => s.ephemeralGrowth),
    show: (v) => CT.UNITS.MIB_HOUR(fixed(v)),
    missing: notReported,
  },
  {
    key: 'read-iops',
    label: R.READ_IOPS,
    bad: 'none',
    read: io((s) => s.readIops),
    show: (v) => fixed(v),
    missing: notFromRuntime,
  },
  {
    key: 'write-iops',
    label: R.WRITE_IOPS,
    bad: 'none',
    read: io((s) => s.writeIops),
    show: (v) => fixed(v),
    missing: notFromRuntime,
  },
];

// The kubelet reports a pull only when a node had to fetch the image, never one it had cached.
const noPull = (): string => CT.NO_PULL;

const STARTUP: RowSpec[] = [
  {
    key: 'started',
    label: R.STARTED,
    bad: 'up',
    read: (s) => (s.startup.count > 0 ? s.startup.startedP95 : null),
    show: (_, s) => CT.UNITS.PAIR(seconds(s.startup.startedP50), seconds(s.startup.startedP95)),
  },
  {
    key: 'ready',
    label: R.READY,
    bad: 'up',
    read: (s) => (s.startup.count > 0 ? s.startup.readyP95 : null),
    show: (_, s) => CT.UNITS.PAIR(seconds(s.startup.readyP50), seconds(s.startup.readyP95)),
  },
  {
    key: 'pull',
    label: R.PULL,
    bad: 'up',
    read: (s) => (s.pulls.count > 0 ? s.pulls.p50 : null),
    show: seconds,
    missing: noPull,
  },
  {
    key: 'image-size',
    label: R.IMAGE_SIZE,
    bad: 'up',
    read: (s) => (s.pulls.imageBytes > 0 ? s.pulls.imageBytes : null),
    show: formatBytes,
    missing: noPull,
  },
  {
    key: 'probes',
    label: R.PROBES,
    bad: 'up',
    read: (s) => s.probes.perPodHour,
    show: (v) => fixed(v, CC.RATIO_DIGITS),
  },
];

// Discovery suggests sizes only from a day of hours.
const sizingMissing = (s: CompareSide): string =>
  s.hours < CC.SIZING_MIN_HOURS ? CT.SIZING_PENDING(s.hours) : CT.MISSING;

const SIZING: RowSpec[] = [
  {
    key: 'cpu-request',
    label: R.CPU_REQUEST,
    bad: 'none',
    read: (s) => s.rightSizing?.cpuRequest ?? null,
    show: formatCpu,
    missing: sizingMissing,
  },
  {
    key: 'cpu-limit',
    label: R.CPU_LIMIT,
    bad: 'none',
    read: (s) => s.rightSizing?.cpuLimit ?? null,
    show: formatCpu,
    missing: sizingMissing,
  },
  {
    key: 'memory-request',
    label: R.MEMORY_REQUEST,
    bad: 'none',
    read: (s) => s.rightSizing?.memoryRequest ?? null,
    show: formatMemory,
    missing: sizingMissing,
  },
  {
    key: 'memory-limit',
    label: R.MEMORY_LIMIT,
    bad: 'none',
    read: (s) => s.rightSizing?.memoryLimit ?? null,
    show: formatMemory,
    missing: sizingMissing,
  },
  {
    key: 'idle-cores',
    label: R.IDLE_CORES,
    bad: 'none',
    read: (s) => s.rightSizing?.idleCores ?? null,
    show: (v) => fixed(v, CC.RATIO_DIGITS),
    missing: sizingMissing,
  },
  {
    key: 'idle-memory',
    label: R.IDLE_MEMORY,
    bad: 'none',
    read: (s) => s.rightSizing?.idleGiB ?? null,
    show: CT.UNITS.GIB,
    missing: sizingMissing,
  },
];

// The compute group's medians come from the charts, so they share its tab.
export const CHARTS_GROUP = 'compute';

const GROUPS: { key: string; label: string; specs: RowSpec[] }[] = [
  { key: CHARTS_GROUP, label: CT.GROUPS.COMPUTE, specs: COMPUTE },
  { key: 'network', label: CT.GROUPS.NETWORK, specs: NETWORK },
  { key: 'storage', label: CT.GROUPS.STORAGE, specs: STORAGE },
  { key: 'startup', label: CT.GROUPS.STARTUP, specs: STARTUP },
  { key: 'sizing', label: CT.GROUPS.SIZING, specs: SIZING },
];

export const COMPARE_GROUPS = GROUPS.map(({ key, label }) => ({ key, label }));

export const mirrorGroups = ({ sides }: ImageComparison): MirrorGroup[] =>
  GROUPS.map(({ key, label, specs }) => ({
    key,
    label,
    rows: specs.map((spec) => rowOf(spec, sides.a, sides.b)),
  }));

// The same rows for one version alone: its values, without a change.
export const versionGroups = (side: CompareSide): RowGroup<VersionRow>[] =>
  GROUPS.map(({ key, label, specs }) => ({
    key,
    label,
    rows: specs.map((spec) => ({
      key: spec.key,
      label: spec.label,
      value: cell(spec, side, spec.read(side)),
    })),
  }));

const judged = (v: CompareVerdict): boolean => v.outcome !== 'insufficient' && v.outcome !== 'none';

const verdictPart = (v: CompareVerdict): string => {
  const metric = CT.METRICS[v.metric];
  const pct = Math.abs(Math.round(v.changePercent));
  if (v.outcome === 'same') return CT.VERDICT.SAME(metric);
  if (v.metric === 'restarts')
    return v.outcome === 'higher' ? CT.VERDICT.RESTARTS_ROSE : CT.VERDICT.RESTARTS_FELL;
  return v.outcome === 'higher' ? CT.VERDICT.ROSE(metric, pct) : CT.VERDICT.FELL(metric, pct);
};

const pillOf = (lead: CompareVerdict | undefined): Pick<VerdictSummary, 'pill' | 'accent'> => {
  if (!lead || lead.outcome === 'same') return { pill: CT.PILLS.SAME };
  const metric = CT.METRICS[lead.metric];
  const pct = Math.abs(Math.round(lead.changePercent));
  return lead.outcome === 'higher'
    ? { pill: CT.PILLS.UP(metric, pct), accent: DEFAULT_COLORS.WARNING }
    : { pill: CT.PILLS.DOWN(metric, pct), accent: DEFAULT_COLORS.SUCCESS };
};

const contextOf = (data: ImageComparison, lead: CompareVerdict): string => {
  const { a, b } = data.sides;
  const parts = [
    CT.CONFIDENCE[lead.confidence],
    ...(data.workload ? [candidateRef(data.workload)] : []),
    CT.CONTEXT.REPLICAS(Math.round(b.pods)),
    CT.CONTEXT.HOURS(a.hours, b.hours),
  ];
  const rollout = data.rollout;
  if (rollout?.hours) parts.push(CT.CONTEXT.ROLLOUT(rollout.hours));
  if (rollout?.stalled) parts.push(CT.CONTEXT.STALLED);
  if (rollout?.rollbacks) parts.push(CT.CONTEXT.ROLLBACKS(rollout.rollbacks));
  const reasons = lead.reasons.map((code) => CT.REASONS[code] ?? code);
  return [
    `${parts[0]}. ${parts.slice(1).join(', ')}.`,
    ...(reasons.length ? [`${capitalize(reasons.join(', '))}.`] : []),
  ].join(' ');
};

const capitalize = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

// The verdict line: the worst change leads (a rise, then a fall), and the sentence says "observed with".
export const verdictSummary = (data: ImageComparison): VerdictSummary => {
  if (data.tier === 3) return { pill: CT.PILLS.CROSS, sentence: CT.VERDICT.CROSS, context: '' };
  const verdicts = data.verdicts.filter(judged);
  if (verdicts.length === 0)
    return { pill: CT.PILLS.INSUFFICIENT, sentence: CT.VERDICT.INSUFFICIENT, context: '' };
  const lead =
    verdicts.find((v) => v.outcome === 'higher') ??
    verdicts.find((v) => v.outcome === 'lower') ??
    verdicts[0];
  const { memory } = data.sides.b;
  const memoryRose = verdicts.some((v) => v.metric === 'memory' && v.outcome === 'higher');
  const ofLimit =
    memoryRose && memory.limit > 0 ? CT.VERDICT.OF_LIMIT(percentOf(memory.p95 / memory.limit)) : '';
  const sentence = `${CT.VERDICT.LEAD}${verdicts.map(verdictPart).join(', ')}${ofLimit}.`;
  return { ...pillOf(lead), sentence, context: contextOf(data, lead) };
};

const valueOf = (metric: 'memory' | 'cpu', p: CompareSide['hourly'][number]): number =>
  metric === 'memory' ? Math.round(p.memory / CC.KIB / CC.KIB) : Math.round(p.cpu);

const seriesOf = (side: CompareSide, metric: 'memory' | 'cpu', series: string): ChartDatum[] =>
  side.hourly.map((p) => ({
    t: new Date(p.t * CC.MS_PER_SECOND),
    value: valueOf(metric, p),
    series,
  }));

// Both versions' hourly medians on one time axis, each its own series, or the one version's alone.
export const chartData = (
  data: ImageComparison,
  metric: 'memory' | 'cpu',
  labels: ChartLabels,
): ChartDatum[] => [
  ...seriesOf(data.sides.a, metric, labels.a),
  ...(labels.b === undefined ? [] : seriesOf(data.sides.b, metric, labels.b)),
];

// The after version's request and limit as lines, and where it first ran when one workload changed versions.
// One version alone marks its own request and limit.
export const chartMarks = (
  data: ImageComparison,
  metric: 'memory' | 'cpu',
  single = false,
): ChartMarks => {
  const side = single ? data.sides.a : data.sides.b;
  const { request, limit } = side[metric];
  const scale = (v: number) => (metric === 'memory' ? Math.round(v / CC.KIB / CC.KIB) : v);
  const rollout =
    !single && data.workload && side.from > 0 ? new Date(side.from * CC.MS_PER_SECOND) : undefined;
  return { request: scale(request), limit: scale(limit), rollout };
};

export const healthAccent = ({ score }: ImageHealth): string => {
  if (score < CC.SCORE_DANGER_BELOW) return DEFAULT_COLORS.DANGER;
  return score < CC.SCORE_WARN_BELOW ? DEFAULT_COLORS.WARNING : DEFAULT_COLORS.SUCCESS;
};

export const healthReasons = ({ reasons }: ImageHealth): string =>
  reasons.map((code) => CT.HEALTH_REASONS[code] ?? code).join(', ');

export const chartTime = (t: Date): string => format(t, TIME_FORMATS.SHORT_DATE_TIME);

export const chartTooltipTitle = (d: ChartDatum): string => chartTime(d.t);

// G2 hands a line's style callback the series' points: the before version dashed, the after one solid.
export const lineDashFor =
  (before: string) =>
  ([first]: ChartDatum[]): number[] =>
    first.series === before ? CC.BEFORE_DASH : CC.SOLID;
