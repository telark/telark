import { SCAN_CONFIG, SEVERITIES, SEVERITY_KEYS, SCAN_TEXTS as T } from '../constants/scan';
import type { ImageVersion } from '../models/images';
import type {
  ScanCounts,
  ScanDiff,
  ScanFinding,
  ScanMeta,
  ScanningSettings,
  ScanRollup,
  ScanSummary,
  ScanTotals,
} from '../models/scan';
import { isSecretName } from './images';
import type { MirrorGroup, Trend } from './compare';

export const sumCounts = (c: ScanCounts): number =>
  c.critical + c.high + c.medium + c.low + c.unknown;

export const severeOf = (totals?: ScanTotals): number =>
  totals ? totals.counts.critical + totals.counts.high : 0;

// Orders repositories by their worst version, one without a scan below a clean one.
export const severityOrder = (rollup?: ScanRollup): number =>
  rollup?.worst
    ? rollup.worst.counts.critical * SCAN_CONFIG.CRITICAL_SORT_WEIGHT + rollup.worst.counts.high
    : -1;

export const reasonText = (reason = 'error'): string => T.REASONS[reason] ?? T.REASONS.error;

export const capitalized = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

// A host and an optional port, as the settings accept it: a DNS name, checked as a Secret's is.
export const isRegistryHost = (value: string): boolean => {
  const [host, ...ports] = value.split(':');
  return (
    value.length <= SCAN_CONFIG.MAX_HOST_CHARS &&
    isSecretName(host) &&
    ports.length <= 1 &&
    ports.every((port) => /^\d{1,5}$/.test(port))
  );
};

export const skipError = (hosts: string[]): string | undefined => {
  const invalid = hosts.find((host) => !isRegistryHost(host));
  if (invalid) return T.SETTINGS.SKIP_INVALID(invalid);
  return hosts.length > SCAN_CONFIG.MAX_SKIPPED ? T.SETTINGS.SKIP_TOO_MANY : undefined;
};

export const scanningChanged = (form: ScanningSettings, saved: ScanningSettings): boolean =>
  form.enabled !== saved.enabled ||
  (form.enabled &&
    (form.rescanIntervalHours !== saved.rescanIntervalHours ||
      form.skipRegistries.join() !== saved.skipRegistries.join()));

// Why the last database refresh failed, or nothing to report.
export const databaseFailure = ({ dbState, dbUpdatedAt }: ScanMeta): string | undefined => {
  if (!dbState || dbState === 'ok') return undefined;
  return dbUpdatedAt
    ? T.SETTINGS.DB_FAILED(reasonText(dbState))
    : T.SETTINGS.FIRST_DB_FAILED(reasonText(dbState));
};

export interface FindingFilter {
  severity: string;
  fixable: boolean;
  search: string;
}

export const filterFindings = (items: ScanFinding[], f: FindingFilter): ScanFinding[] => {
  const query = f.search.trim().toLowerCase();
  return items.filter(
    (i) =>
      (!f.severity || i.severity === f.severity) &&
      (!f.fixable || Boolean(i.fixedVersion)) &&
      (!query || i.id.toLowerCase().includes(query) || i.package.toLowerCase().includes(query)),
  );
};

// The running version with the fewest critical and high findings, when it beats the open one.
export const saferVersion = (
  versions: ImageVersion[],
  open: ImageVersion,
): { version: ImageVersion; fewer: number } | null => {
  if (!open.scan?.findings) return null;
  const mine = severeOf(open.scan.findings);
  const best = versions
    .filter((v) => v.running && v.digest !== open.digest && v.scan?.findings)
    .sort((x, y) => severeOf(x.scan?.findings) - severeOf(y.scan?.findings))
    .at(0);
  const fewer = best ? mine - severeOf(best.scan?.findings) : 0;
  return best && fewer > 0 ? { version: best, fewer } : null;
};

const trendOf = (change: number): Trend => {
  if (change === 0) return 'same';
  return change > 0 ? 'worse' : 'better';
};
const signed = (change: number): string => (change > 0 ? `+${change}` : String(change));

export const securityGroup = (a: ScanTotals, b: ScanTotals): MirrorGroup => {
  const row = (key: string, label: string, before: number, after: number, graded = true) => ({
    key,
    label,
    a: String(before),
    b: String(after),
    delta: before === after ? 'same' : signed(after - before),
    trend: graded ? trendOf(after - before) : ('same' as Trend),
  });
  return {
    key: 'security',
    label: T.COMPARE.TITLE,
    rows: [
      ...SEVERITIES.filter((s) => s !== 'UNKNOWN' || a.counts.unknown + b.counts.unknown > 0).map(
        (s) => row(s, T.SEVERITY[s], a.counts[SEVERITY_KEYS[s]], b.counts[SEVERITY_KEYS[s]]),
      ),
      row('fixable', T.COMPARE.FIXABLE, sumCounts(a.fixable), sumCounts(b.fixable), false),
    ],
  };
};

// Judged on critical and high alone: those are the ones that decide an upgrade.
export const securityVerdict = (diff: ScanDiff): { pill: string; better?: boolean } => {
  const severe = (c: ScanCounts) => c.critical + c.high;
  const added = severe(diff.introduced.counts);
  const gone = severe(diff.resolved.counts);
  if (added === gone) return { pill: added === 0 ? T.COMPARE.SAME : T.COMPARE.MIXED };
  return added > gone
    ? { pill: T.COMPARE.RISKIER, better: false }
    : { pill: T.COMPARE.SAFER, better: true };
};

export const isScanned = (scan?: ScanSummary): scan is ScanSummary & { findings: ScanTotals } =>
  scan?.state === 'scanned' && scan.findings !== undefined;
