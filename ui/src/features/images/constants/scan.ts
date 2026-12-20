import { DEFAULT_COLORS } from '../../../constants';
import { pluralize } from '../../../utils/helpers/format';
import { HELM_UPGRADE } from '../../settings/sections/insightsGovernance/constants';
import type { ScanCounts, Severity } from '../models/scan';

export const SEVERITIES: readonly Severity[] = ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW', 'UNKNOWN'];

export const SEVERITY_KEYS: Record<Severity, keyof ScanCounts> = {
  CRITICAL: 'critical',
  HIGH: 'high',
  MEDIUM: 'medium',
  LOW: 'low',
  UNKNOWN: 'unknown',
};

// Two reds and an amber, the neutral pill for the rest.
export const SEVERITY_ACCENTS: Partial<Record<Severity, string>> = {
  CRITICAL: DEFAULT_COLORS.DANGER_STRONG,
  HIGH: DEFAULT_COLORS.DANGER,
  MEDIUM: DEFAULT_COLORS.WARNING,
};

export const SCAN_CONFIG = {
  SCORE_DIGITS: 1,
  FINDINGS_PAGE_SIZE: 10,
  DIFF_PAGE_SIZE: 5,
  SEARCH_MIN_PX: 240,
  VERSION_SELECT_PX: 260,
  FINDING_WIDTHS: {
    ID: 300,
    SEVERITY: 96,
    SCORE: 72,
    PACKAGE: 180,
    INSTALLED: 148,
    FIXED: 160,
    FOUND: 120,
  },
  RESCAN_HOURS: [6, 12, 24, 48, 168],
  DEFAULT_RESCAN_HOURS: 24,
  HOURS_PER_DAY: 24,
  // From here on, whole days read better than hours.
  MIN_HOURS_AS_DAYS: 48,
  MAX_SKIPPED: 50,
  MAX_HOST_CHARS: 253,
  // The most findings discovery answers in one read.
  MAX_READ: 500,
  // One critical outweighs any number of high a version can have.
  CRITICAL_SORT_WEIGHT: 100_000,
  // How often a requested scan is looked for.
  SCAN_POLL_MS: 10_000,
} as const;

export const SCAN_TEXTS = {
  SEVERITY: {
    CRITICAL: 'Critical',
    HIGH: 'High',
    MEDIUM: 'Medium',
    LOW: 'Low',
    UNKNOWN: 'Unknown',
  },
  ALL: 'All',
  COUNT: (count: number, severity: string) => `${count} ${severity.toLowerCase()}`,
  TOTAL: (total: number, fixable: number) => `${total} in total, ${fixable} fixable`,
  NONE: 'None known',
  PENDING: 'Waiting for a scan',
  FAILED: 'Scan failed',
  UNSUPPORTED: 'Not supported',
  SKIPPED: 'Registry skipped',
  PARTIAL: (scanned: number, all: number) => `${scanned} of ${all} versions scanned`,
  REASONS: {
    authentication: 'the registry refused the sign-in',
    not_found: 'the image is no longer in the registry',
    unreachable: 'the registry could not be reached',
    too_large: 'the image is over the size limit',
    timeout: 'the scan ran out of time',
    platform: 'no image for this platform',
    database: 'no vulnerability database yet',
    error: 'the scanner hit an error',
  } as Record<string, string>,
  TAB: 'Vulnerabilities',
  VERSION: 'Version',
  SCAN_NOW: 'Scan now',
  SCANNING: 'Scanning',
  SCAN_REQUESTED: 'Scan requested',
  SCAN_REQUEST_FAILED:
    "Couldn't request the scan: the scanner is not answering. Try again in a minute.",
  SCAN_DENIED: 'Scanning a version needs Contributor access to Inventory.',
  SEARCH: 'Search by ID or package',
  FIXABLE_ONLY: 'Fixable only',
  SCANNED_AT: 'Scanned',
  DB_AT: 'Database from',
  OS_END_OF_LIFE: (os: string) =>
    `${os} no longer gets security updates, so this list may be incomplete.`,
  SAFER: (fewer: number) => ` already runs in this cluster with ${fewer} fewer critical or high.`,
  COMPARE_WITH: 'Compare',
  FINDING_COLUMNS: {
    ID: 'Vulnerability',
    SEVERITY: 'Severity',
    SCORE: 'CVSS',
    PACKAGE: 'Package',
    INSTALLED: 'Installed',
    FIXED: 'Fixed in',
    FOUND: 'First found',
  },
  NO_FIX: 'No fix yet',
  NO_SCORE: 'No score',
  SEVERITY_SOURCE: (source: string) => `Severity from ${source}`,
  NEW_TAG: 'New',
  NO_MATCH: 'No vulnerability matches the filters.',
  STATES: {
    CLEAN: {
      TITLE: 'No known vulnerabilities',
      DESCRIPTION:
        'The last scan found none in this version. It is checked again when the database updates.',
    },
    PENDING: {
      TITLE: 'Waiting for its first scan',
      DESCRIPTION:
        'The scanner takes one image at a time. The results show here when its turn ends.',
    },
    FAILED: { TITLE: 'The scan failed' },
    UNSUPPORTED: {
      TITLE: 'This image cannot be scanned',
      DESCRIPTION:
        'It holds no operating system or package list the scanner can read. That says nothing about its vulnerabilities.',
    },
    SKIPPED: {
      TITLE: 'This registry is skipped',
      DESCRIPTION: 'The scanning settings leave its images out.',
    },
    PAUSED: {
      TITLE: 'Scanning is off',
      DESCRIPTION:
        'Turn it on in Settings, Inventory to look for known vulnerabilities in the running images.',
    },
    ABSENT: {
      TITLE: 'The scanner is not installed',
      DESCRIPTION: 'Install it to look for known vulnerabilities in the running images.',
    },
  },
  OPEN_SETTINGS: 'Open settings',
  FAILED_DESCRIPTION: (reason: string) =>
    `Reason: ${reason}. Nothing is known about this version until a scan succeeds.`,
  USAGE: 'Usage',
  COMPARE: {
    TITLE: 'Security',
    SAFER: 'Safer',
    RISKIER: 'Riskier',
    MIXED: 'Mixed',
    SAME: 'Unchanged',
    SENTENCE: (introduced: number, resolved: number, unchanged: number) =>
      `The after version resolves ${resolved}, introduces ${introduced} and keeps ${unchanged}.`,
    INTRODUCED: 'Introduced',
    RESOLVED: 'Resolved',
    UNCHANGED: 'Unchanged',
    FIXABLE: 'Fixable',
    NO_SCAN: 'Both versions need a scan before their vulnerabilities can be compared.',
    EMPTY: 'None in this group.',
    CUT: (shown: number, total: number) => `Lists the ${shown} most severe of ${total}.`,
  },
  SETTINGS: {
    TITLE: 'Vulnerability scanning',
    DESCRIPTION:
      'Looks for known vulnerabilities in every running image. Nothing about your images leaves the cluster.',
    ENABLED: 'Scan running images',
    ENABLED_HINT:
      'Each new version is scanned once, then checked again as new vulnerabilities are published.',
    INTERVAL: 'Check again every',
    HOURS: (hours: number) =>
      hours >= SCAN_CONFIG.MIN_HOURS_AS_DAYS && hours % SCAN_CONFIG.HOURS_PER_DAY === 0
        ? pluralize(hours / SCAN_CONFIG.HOURS_PER_DAY, 'day')
        : pluralize(hours, 'hour'),
    SKIP: 'Registries to skip',
    SKIP_HINT: 'Images from these hosts are never scanned.',
    SKIP_INVALID: (host: string) =>
      `${host} is not a registry host. Enter one such as registry.example.com:5000.`,
    SKIP_TOO_MANY: 'At most 50 registries can be skipped.',
    SKIP_PLACEHOLDER: 'registry.example.com',
    STATUS: 'Status',
    STATUS_LINE: (versions: number) => `${pluralize(versions, 'version')} scanned`,
    NO_DATABASE: 'no vulnerability database yet',
    FIRST_DB_FAILED: (reason: string) => `The database download failed: ${reason}.`,
    DB_FAILED: (reason: string) =>
      `The last database update failed: ${reason}. Results stay on the older database until one succeeds.`,
    INSTALL: 'Install the scanner',
    CLI: 'telark scan enable',
    HELM: `${HELM_UPGRADE}services.scanner.enabled=true`,
    SAVE: 'Save',
    SAVED: 'Scanning settings saved',
    SAVE_FAILED: "Couldn't save the scanning settings",
    READ_ONLY: 'Your role cannot change image settings.',
  },
} as const;
