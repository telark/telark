import { describe, expect, it } from 'vitest';
import {
  buildScanCounts,
  buildScanFinding,
  buildScanTotals,
  buildRepositorySummary,
} from '../../../test/factories/images';
import { SCAN_TEXTS as T } from '../constants/scan';
import type { ScanMeta } from '../models/scan';
import { filterRepositories } from './images';
import {
  databaseFailure,
  filterFindings,
  isRegistryHost,
  securityVerdict,
  skipError,
} from './scan';

const group = (counts = {}) => ({
  total: 0,
  counts: buildScanCounts(counts),
  fixable: buildScanCounts(),
  items: [],
});
const meta = (dbState: string, dbUpdatedAt: number): ScanMeta => ({
  engine: 'x',
  dbState,
  dbUpdatedAt,
  dbCheckedAt: 1,
  versions: 1,
});

describe('scan utils', () => {
  it.each([
    ['registry.example.com:5000', true],
    ['localhost', true],
    ['https://registry.example.com', false],
    ['registry.example.com/team', false],
    ['registry.example.com:500000', false],
    ['a:1:2', false],
  ])('reads %s as a registry host: %s', (host, valid) => {
    expect(isRegistryHost(host)).toBe(valid);
  });

  it('caps the skipped registries', () => {
    const hosts = Array.from({ length: 51 }, (_, i) => `r${i}.example.com`);
    expect(skipError(hosts)).toBe(T.SETTINGS.SKIP_TOO_MANY);
    expect(skipError(hosts.slice(1))).toBeUndefined();
  });

  it('tells a first download that failed from a stale database', () => {
    expect(databaseFailure(meta('ok', 1))).toBeUndefined();
    expect(databaseFailure(meta('timeout', 0))).toBe(T.SETTINGS.FIRST_DB_FAILED(T.REASONS.timeout));
    expect(databaseFailure(meta('odd', 1))).toBe(T.SETTINGS.DB_FAILED(T.REASONS.error));
  });

  it.each([
    [{ critical: 1 }, {}, T.COMPARE.RISKIER],
    [{}, { high: 1 }, T.COMPARE.SAFER],
    [{ high: 1 }, { high: 1 }, T.COMPARE.MIXED],
    [{ low: 4 }, {}, T.COMPARE.SAME],
  ])('judges %o introduced and %o resolved', (introduced, resolved, pill) => {
    const diff = {
      a: 'a',
      b: 'b',
      introduced: group(introduced),
      resolved: group(resolved),
      unchanged: group(),
    };
    expect(securityVerdict(diff).pill).toBe(pill);
  });

  it('filters findings by severity, fix and text', () => {
    const fixed = buildScanFinding({ fixedVersion: '2', package: 'openssl' });
    const items = [fixed, buildScanFinding({ severity: 'LOW' })];
    const none = { severity: '', fixable: false, search: '' };
    expect(filterFindings(items, { ...none, severity: 'HIGH' })).toEqual([fixed]);
    expect(filterFindings(items, { ...none, fixable: true })).toEqual([fixed]);
    expect(filterFindings(items, { ...none, search: 'OPENSSL' })).toEqual([fixed]);
  });

  it('matches a repository on its worst version, and never one without a scan', () => {
    const rollup = { scanned: 1, pending: 0, failed: 0, unsupported: 0, skipped: 0 };
    const high = buildRepositorySummary({
      scan: { ...rollup, worst: buildScanTotals({ high: 1 }) },
    });
    const rows = [
      high,
      buildRepositorySummary(),
      buildRepositorySummary({ scan: { ...rollup, scanned: 0, failed: 1 } }),
    ];
    expect(filterRepositories(rows, { severity: [T.SEVERITY.HIGH] }, '')).toEqual([high]);
    expect(filterRepositories(rows, { severity: [T.SEVERITY.CRITICAL] }, '')).toEqual([]);
    expect(filterRepositories(rows, {}, '')).toHaveLength(3);
  });
});
