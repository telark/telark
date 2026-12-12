import { describe, expect, it } from 'vitest';
import { DEFAULT_COLORS } from '../../../constants';
import {
  buildCompareSide,
  buildImageComparison,
  buildVerdict,
} from '../../../test/factories/compare';
import { buildImageVersion, IMAGES_NOW_S } from '../../../test/factories/images';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../constants/compare';
import type { CompareSide, ImageComparison } from '../models/compare';
import {
  chartData,
  chartMarks,
  chartTime,
  chartTooltipTitle,
  chosenWorkload,
  compareQuery,
  defaultPair,
  defaultVersion,
  formatBytes,
  healthAccent,
  healthReasons,
  lineDashFor,
  mirrorGroups,
  sideCaption,
  spanCaption,
  verdictSummary,
  versionGroups,
  versionOptions,
  type MirrorRow,
} from './compare';

const MIB = 1_048_576;
const WEB = { namespace: 'payments', kind: 'deployment', name: 'checkout', container: 'app' };

const rowOf = (comparison: ImageComparison, key: string): MirrorRow => {
  const row = mirrorGroups(comparison)
    .flatMap((group) => group.rows)
    .find((r) => r.key === key);
  if (!row) throw new Error(`no row ${key}`);
  return row;
};

const pairOf = (a: Partial<CompareSide>, b: Partial<CompareSide>) =>
  buildImageComparison({ sides: { a: buildCompareSide(a), b: buildCompareSide(b) } });

describe('compare queries and pairs', () => {
  it('builds the query, with the workload only when chosen', () => {
    expect(compareQuery('r', 'x', 'y', '')).toBe('name=r&a=x&b=y');
    expect(compareQuery('r', 'x', 'y', 'w')).toBe('name=r&a=x&b=y&workload=w');
    expect(compareQuery('r', 'x', '', '')).toBe('name=r&a=x');
  });

  it('picks the newest pair, by order or by arrival', () => {
    const early = buildImageVersion({ firstSeen: IMAGES_NOW_S - 10 });
    const late = buildImageVersion({ firstSeen: IMAGES_NOW_S });
    expect(defaultPair([early], true)).toBeNull();
    expect(defaultPair([early, late], true)).toEqual({ a: 1, b: 0 });
    expect(defaultPair([early, late], false)).toEqual({ a: 0, b: 1 });
  });

  it('picks the newest running version, or the newest when none runs', () => {
    const early = buildImageVersion({ firstSeen: IMAGES_NOW_S - 10, running: true });
    const late = buildImageVersion({ firstSeen: IMAGES_NOW_S, running: false });
    const stopped = { ...early, running: false };
    expect(defaultVersion([late, early], true)).toBe(1);
    expect(defaultVersion([early, late], false)).toBe(0);
    expect(defaultVersion([stopped, late], false)).toBe(1);
  });

  it('offers every version but the other side', () => {
    const versions = [buildImageVersion({ tags: ['1.0'] }), buildImageVersion({ tags: [] })];
    expect(versionOptions(versions, 1).map((o) => o.disabled)).toEqual([false, true]);
    expect(versionOptions(versions).map((o) => o.disabled)).toEqual([false, false]);
  });

  it.each([
    ['the chosen one', 'w', buildImageComparison(), 'w'],
    [
      "discovery's pick",
      '',
      buildImageComparison({ workload: WEB }),
      'payments/deployment/checkout/app',
    ],
    ['nothing without a pick', '', buildImageComparison({ workload: null }), ''],
    ['nothing before an answer', '', null, ''],
  ])('chooses %s', (_case, chosen, comparison, want) => {
    expect(chosenWorkload(chosen, comparison)).toBe(want);
  });

  it('captions a side', () => {
    expect(sideCaption(CT.BEFORE, buildCompareSide({ workloads: 1, hours: 1 }))).toBe(
      'Before, 1 workload, 1 hour',
    );
    expect(sideCaption(CT.AFTER, buildCompareSide({ workloads: 2, hours: 24 }))).toBe(
      'After, 2 workloads, 24 hours',
    );
    expect(spanCaption(buildCompareSide({ workloads: 2, hours: 1 }))).toBe('2 workloads, 1 hour');
  });
});

describe('formatBytes', () => {
  it.each([
    [512, '512 B'],
    [2048, '2.0 KiB'],
    [3 * MIB, '3.0 MiB'],
    [2 ** 52, '4096.0 TiB'],
  ])('formats %d', (bytes, want) => {
    expect(formatBytes(bytes)).toBe(want);
  });
});

describe('mirrorGroups', () => {
  it('reads every metric of both sides with its change', () => {
    const comparison = pairOf(
      { memory: { ...buildCompareSide().memory, p95: 160 * MIB } },
      {
        memoryTrend: { slope: 1.5, likelyLeak: true, pageCache: 0 },
        cpu: { ...buildCompareSide().cpu, median: 80 },
      },
    );
    expect(rowOf(comparison, 'memory-of-limit')).toMatchObject({
      a: '50%',
      b: '67%',
      delta: '+17 pts',
      trend: 'worse',
    });
    expect(rowOf(comparison, 'cpu-median')).toMatchObject({
      a: '112m',
      b: '80m',
      delta: '-29%',
      trend: 'better',
    });
    expect(rowOf(comparison, 'memory-trend').b).toBe(CT.UNITS.LEAK('1.5'));
    expect(rowOf(comparison, 'restarts')).toMatchObject({ delta: '0%', trend: 'same' });
    expect(rowOf(comparison, 'rx')).toMatchObject({ a: '2.0 KiB/s', trend: 'same' });
    expect(rowOf(comparison, 'started').a).toBe('4.0 s / 6.0 s');
    expect(rowOf(comparison, 'cpu-request').a).toBe('290m');
  });

  it('says what a side lacks', () => {
    const missing = pairOf(
      {
        network: { ...buildCompareSide().network, reported: false, hostNetwork: true },
        storage: { ...buildCompareSide().storage, reported: false, ioReported: false },
        throttling: { reported: false, ratio: 0 },
        memory: { ...buildCompareSide().memory, limit: 0 },
        startup: { count: 0, startedP50: 0, startedP95: 0, readyP50: 0, readyP95: 0 },
        pulls: { count: 0, p50: 0, imageBytes: 0 },
        rightSizing: undefined,
        oomKillsPerPodDay: 0,
      },
      { network: { ...buildCompareSide().network, reported: false }, oomKillsPerPodDay: 0.5 },
    );
    expect(rowOf(missing, 'rx')).toMatchObject({
      a: CT.HOST_NETWORK,
      b: CT.NOT_REPORTED,
      delta: CT.MISSING,
    });
    expect(rowOf(missing, 'ephemeral').a).toBe(CT.NOT_REPORTED);
    expect(rowOf(missing, 'read-iops').a).toBe(CT.NOT_REPORTED_RUNTIME);
    expect(rowOf(missing, 'throttled').a).toBe(CT.NO_CPU_LIMIT);
    expect(rowOf(missing, 'memory-of-limit').a).toBe(CT.MISSING);
    expect(rowOf(missing, 'started').a).toBe(CT.MISSING);
    expect(rowOf(missing, 'pull').a).toBe(CT.NO_PULL);
    expect(rowOf(missing, 'image-size').a).toBe(CT.NO_PULL);
    expect(rowOf(missing, 'idle-memory').a).toBe(CT.MISSING);
    expect(rowOf(missing, 'oom')).toMatchObject({ delta: CT.UNITS.PLUS('0.5'), trend: 'worse' });
  });

  it('reads a change from a measured zero in the row unit', () => {
    const side = buildCompareSide();
    const fromZero = pairOf(
      {
        cpu: { ...side.cpu, median: 0 },
        storage: { ...side.storage, ephemeralGrowth: 0 },
        memoryTrend: { ...side.memoryTrend, slope: 0 },
      },
      {
        cpu: { ...side.cpu, median: 1 },
        storage: { ...side.storage, ephemeralGrowth: -2 },
        memoryTrend: { ...side.memoryTrend, slope: -0.5 },
      },
    );
    expect(rowOf(fromZero, 'cpu-median')).toMatchObject({
      a: '0m',
      b: '1m',
      delta: CT.UNITS.PLUS('1m'),
      trend: 'worse',
    });
    expect(rowOf(fromZero, 'ephemeral-growth')).toMatchObject({
      delta: CT.UNITS.MIB_HOUR('-2.0'),
      trend: 'better',
    });
    expect(rowOf(fromZero, 'memory-trend')).toMatchObject({
      delta: CT.UNITS.MIB_HOUR('-0.5'),
      trend: 'same',
    });
  });
});

describe('versionGroups', () => {
  const valueOf = (side: CompareSide, key: string): string | undefined =>
    versionGroups(side)
      .flatMap((group) => group.rows)
      .find((row) => row.key === key)?.value;

  it('reads every metric of one version, without a change', () => {
    const side = buildCompareSide();
    expect(versionGroups(side).map((group) => group.label)).toEqual(
      mirrorGroups(buildImageComparison()).map((group) => group.label),
    );
    expect(valueOf(side, 'cpu-median')).toBe('112m');
    expect(valueOf(side, 'cpu-request')).toBe('290m');
  });

  it('says sizing waits for a day of samples', () => {
    const young = buildCompareSide({ hours: CC.SIZING_MIN_HOURS - 1, rightSizing: undefined });
    expect(valueOf(young, 'cpu-request')).toBe('Needs 24 h of samples (23 so far)');
    expect(valueOf(young, 'idle-memory')).toBe(CT.SIZING_PENDING(CC.SIZING_MIN_HOURS - 1));
  });
});

describe('verdictSummary', () => {
  it('gives no verdict across workloads or without data', () => {
    expect(verdictSummary(buildImageComparison({ tier: 3 })).pill).toBe(CT.PILLS.CROSS);
    const thin = buildImageComparison({
      verdicts: [buildVerdict({ outcome: 'insufficient' }), buildVerdict({ outcome: 'none' })],
    });
    expect(verdictSummary(thin)).toEqual({
      pill: CT.PILLS.INSUFFICIENT,
      sentence: CT.VERDICT.INSUFFICIENT,
      context: '',
    });
  });

  it('leads with a rise and says how close memory runs to its limit', () => {
    const rise = buildImageComparison({
      verdicts: [
        buildVerdict({ metric: 'cpu', outcome: 'lower', changePercent: -12 }),
        buildVerdict({
          outcome: 'higher',
          changePercent: 27,
          confidence: 'medium',
          reasons: ['resources_changed', 'mystery'],
        }),
        buildVerdict({ metric: 'restarts', outcome: 'higher' }),
      ],
      rollout: { hours: 2, stalled: true, rollbacks: 1 },
    });
    const summary = verdictSummary(rise);
    expect(summary).toMatchObject({
      pill: CT.PILLS.UP('Memory', 27),
      accent: DEFAULT_COLORS.WARNING,
    });
    expect(summary.sentence).toBe(
      `${CT.VERDICT.LEAD}${CT.VERDICT.FELL('CPU', 12)}, ${CT.VERDICT.ROSE('Memory', 27)}, ${CT.VERDICT.RESTARTS_ROSE}${CT.VERDICT.OF_LIMIT(67)}.`,
    );
    expect(summary.context).toBe(
      'Medium confidence. payments/deployment/checkout/app, 3 replicas, 24 hours before and 24 after, both ran for 2 hours, the rollout stalled, one rollback. Requests or limits also changed, mystery.',
    );
  });

  it('names a fall and an unchanged pair', () => {
    const fall = buildImageComparison({
      workload: null,
      rollout: null,
      verdicts: [buildVerdict({ metric: 'restarts', outcome: 'lower', changePercent: -50 })],
    });
    expect(verdictSummary(fall)).toMatchObject({
      pill: CT.PILLS.DOWN('Restarts', 50),
      accent: DEFAULT_COLORS.SUCCESS,
    });
    expect(verdictSummary(fall).sentence).toContain(CT.VERDICT.RESTARTS_FELL);
    expect(verdictSummary(fall).context).toBe(
      'High confidence. 3 replicas, 24 hours before and 24 after.',
    );
    const same = verdictSummary(
      buildImageComparison({ rollout: { hours: 0, stalled: false, rollbacks: 3 } }),
    );
    expect(same).toMatchObject({ pill: CT.PILLS.SAME });
    expect(same.accent).toBeUndefined();
    expect(same.sentence).toBe(
      `${CT.VERDICT.LEAD}${CT.VERDICT.SAME('Memory')}, ${CT.VERDICT.SAME('CPU')}, ${CT.VERDICT.SAME('Restarts')}.`,
    );
    expect(same.context).toContain('3 rollbacks');
  });

  it('skips the limit when memory has none', () => {
    const noLimit = buildImageComparison({
      sides: {
        a: buildCompareSide(),
        b: buildCompareSide({ memory: { ...buildCompareSide().memory, limit: 0 } }),
      },
      verdicts: [buildVerdict({ outcome: 'higher', changePercent: 15 })],
    });
    expect(verdictSummary(noLimit).sentence).toBe(
      `${CT.VERDICT.LEAD}${CT.VERDICT.ROSE('Memory', 15)}.`,
    );
  });
});

describe('charts', () => {
  const comparison = buildImageComparison();
  const labels = { a: 'before', b: 'after' };

  it('puts both sides on one axis, memory in MiB', () => {
    const memory = chartData(comparison, 'memory', labels);
    expect(memory).toHaveLength(48);
    expect(memory[0]).toMatchObject({ value: 182, series: 'before' });
    expect(chartData(comparison, 'cpu', labels)[47]).toMatchObject({ value: 112, series: 'after' });
  });

  it('marks the request, the limit and the rollout of one workload', () => {
    expect(chartMarks(comparison, 'memory')).toEqual({
      request: 256,
      limit: 320,
      rollout: new Date(comparison.sides.b.from * CC.MS_PER_SECOND),
    });
    expect(chartMarks(buildImageComparison({ workload: null }), 'cpu').rollout).toBeUndefined();
  });

  it('draws one version alone with its own request and limit, and no rollout', () => {
    expect(chartData(comparison, 'memory', { a: 'only' })).toHaveLength(24);
    expect(chartMarks(comparison, 'memory', true)).toEqual({
      request: Math.round(comparison.sides.a.memory.request / MIB),
      limit: Math.round(comparison.sides.a.memory.limit / MIB),
      rollout: undefined,
    });
  });

  it('dashes the before line and titles each point', () => {
    const point = { t: new Date(IMAGES_NOW_S * CC.MS_PER_SECOND), value: 1, series: 'before' };
    expect(lineDashFor('before')([point])).toBe(CC.BEFORE_DASH);
    expect(lineDashFor('after')([point])).toBe(CC.SOLID);
    expect(chartTooltipTitle(point)).toBe(chartTime(point.t));
  });
});

describe('health', () => {
  it.each([
    [40, DEFAULT_COLORS.DANGER],
    [70, DEFAULT_COLORS.WARNING],
    [95, DEFAULT_COLORS.SUCCESS],
  ])('colors a score of %d', (score, accent) => {
    expect(healthAccent({ score, reasons: [], at: 0 })).toBe(accent);
  });

  it('words its reasons, keeping an unknown code', () => {
    expect(healthReasons({ score: 50, reasons: ['restarts', 'new_code'], at: 0 })).toBe(
      'Restarts, new_code',
    );
  });
});
