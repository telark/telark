// Mirrors discovery's scan records (internal/data/images). Timestamps are unix seconds.

export type Severity = 'CRITICAL' | 'HIGH' | 'MEDIUM' | 'LOW' | 'UNKNOWN';
export type ScanState = 'scanned' | 'failed' | 'unsupported' | 'skipped';
export type ScanCounts = Record<'critical' | 'high' | 'medium' | 'low' | 'unknown', number>;

export interface ScanTotals {
  total: number;
  counts: ScanCounts;
  fixable: ScanCounts;
  // Disclosed after the version's first scan.
  new: ScanCounts;
  newAt?: number;
}

export interface ScanSummary {
  repository: string;
  state: ScanState;
  reason?: string;
  os?: string;
  osEndOfLife?: boolean;
  firstScannedAt?: number;
  scannedAt: number;
  dbUpdatedAt?: number;
  // Only when scanned: a failed or unsupported version has no totals, never zero ones.
  findings?: ScanTotals;
}

export interface ScanRollup {
  scanned: number;
  pending: number;
  failed: number;
  unsupported: number;
  skipped: number;
  worst?: ScanTotals;
}

export interface ScanMeta {
  engine: string;
  // 'ok', or the reason the last refresh failed.
  dbState: string;
  // 0 until a database was downloaded.
  dbUpdatedAt: number;
  dbCheckedAt: number;
  versions: number;
}

export interface ScanningStatus {
  available: boolean;
  enabled: boolean;
  database?: ScanMeta;
}

// TelarkConfig's spec.images.scanning.
export interface ScanningSettings {
  enabled: boolean;
  rescanIntervalHours: number;
  skipRegistries: string[];
}

export interface ScanFinding {
  id: string;
  package: string;
  version: string;
  fixedVersion?: string;
  severity: Severity;
  severitySource?: string;
  // The CVSS base score, absent when no source scored it.
  score?: number;
  status?: string;
  title?: string;
  // Empty or absent unless it is an https link.
  url?: string;
  type?: string;
  target?: string;
  firstSeenAt: number;
}

export interface ScanFindingsPage {
  digest: string;
  summary: ScanSummary;
  total: number;
  offset: number;
  items: ScanFinding[];
}

export interface ScanDiffGroup {
  total: number;
  counts: ScanCounts;
  fixable: ScanCounts;
  items: ScanFinding[];
}

export interface ScanDiff {
  a: string;
  b: string;
  introduced: ScanDiffGroup;
  resolved: ScanDiffGroup;
  unchanged: ScanDiffGroup;
}
