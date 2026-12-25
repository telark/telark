import type { MessageInstance } from 'antd/lib/message/interface';
import type { ExtendedAxiosError } from '../../../api/client/normalize';
import { connectivityIssueFrom } from '../../../api/client/health-interceptor';
import { APP_ROUTES, HTTP_STATUS } from '../../../constants';
import { extractErrorMessage } from '../../../utils/helpers/format';
import {
  IMAGE_FILTER_KEYS,
  IMAGES_CONFIG,
  IMAGES_TEXTS,
  SECRET_NAME_MAX,
} from '../constants/images';
import { SCAN_TEXTS, SEVERITIES, SEVERITY_KEYS } from '../constants/scan';
import type { ScanRollup } from '../models/scan';
import type {
  ImageAppRef,
  ImageDetailsState,
  ImageVersion,
  RepositorySummary,
  WorkloadPull,
  WorkloadRef,
} from '../models/images';

// A 4xx carries the server's reason and a connectivity failure keeps its own text (the
// unreachable state); anything else reads as the page's own failure line.
export const failureText = (error: unknown, fallback: string): string => {
  const text = extractErrorMessage(error, fallback);
  const status = (error as ExtendedAxiosError)?.response?.status ?? 0;
  const definite = status >= HTTP_STATUS.BAD_REQUEST && status < HTTP_STATUS.INTERNAL_SERVER_ERROR;
  return definite || connectivityIssueFrom(text) ? text : fallback;
};

export const isNotFound = (error: unknown): boolean =>
  (error as ExtendedAxiosError)?.normalized?.isNotFound === true;

// "sha256:4f1c…" → "4f1c2a9b3d7e": the hex after the algorithm, cut for display.
export const shortDigest = (digest: string): string =>
  digest.slice(digest.indexOf(':') + 1).slice(0, IMAGES_CONFIG.SHORT_DIGEST_CHARS);

// Unix seconds to the ISO string the date components read.
export const isoFromUnix = (seconds: number): string => new Date(seconds * 1000).toISOString();

export const workloadLabel = (ref: Pick<WorkloadRef, 'namespace' | 'kind' | 'name'>): string =>
  `${ref.namespace}/${ref.kind}/${ref.name}`;

const asList = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : []);

// A row shows its worst scanned version, so that is the one the filter reads. A repository without a
// scan matches no severity.
const hasSeverity = (rollup: ScanRollup | undefined, wanted: ReadonlySet<string>): boolean =>
  wanted.size === 0 ||
  SEVERITIES.some(
    (s) => wanted.has(SCAN_TEXTS.SEVERITY[s]) && (rollup?.worst?.counts[SEVERITY_KEYS[s]] ?? 0) > 0,
  );

export const filterRepositories = (
  rows: RepositorySummary[],
  filters: Record<string, unknown>,
  search: string,
): RepositorySummary[] => {
  const query = search.trim().toLowerCase();
  const namespaces = new Set(asList(filters[IMAGE_FILTER_KEYS.NAMESPACE]));
  const apps = new Set(asList(filters[IMAGE_FILTER_KEYS.APPLICATION]));
  const severities = new Set(asList(filters[IMAGE_FILTER_KEYS.SEVERITY]));
  const moved = filters[IMAGE_FILTER_KEYS.TAG_MOVED];
  return rows.filter(
    (row) =>
      (!query || row.repository.toLowerCase().includes(query)) &&
      (namespaces.size === 0 || row.namespaces.some((ns) => namespaces.has(ns))) &&
      (apps.size === 0 || (row.applications ?? []).some((app) => apps.has(app.name))) &&
      hasSeverity(row.scan, severities) &&
      (!moved ||
        moved === IMAGES_TEXTS.FILTER.ANY ||
        row.tagMoved === (moved === IMAGES_TEXTS.FILTER.MOVED)),
  );
};

export const namespacesOf = (rows: RepositorySummary[]): string[] =>
  [...new Set(rows.flatMap((row) => row.namespaces))].sort((a, b) => a.localeCompare(b));

export const appLabel = (app: ImageAppRef): string => app.displayName || app.name;

export const applicationRoute = (name: string): string =>
  APP_ROUTES.APPLICATION_DETAILS.replace(':name', name);

// Every application the rows name, once, by label.
export const applicationsOf = (rows: RepositorySummary[]): ImageAppRef[] => {
  const byName = new Map(rows.flatMap((row) => row.applications ?? []).map((a) => [a.name, a]));
  return [...byName.values()].sort((a, b) => appLabel(a).localeCompare(appLabel(b)));
};

// "ghcr.io/team/app" → host "ghcr.io", path "team/app". A first segment without a dot, colon or
// "localhost" is a path, so the host stays empty.
export const splitRepository = (repository: string): { host: string; path: string } => {
  const slash = repository.indexOf('/');
  const first = repository.slice(0, slash);
  const isHost = slash > 0 && (first.includes('.') || first.includes(':') || first === 'localhost');
  return isHost
    ? { host: first, path: repository.slice(slash + 1) }
    : { host: '', path: repository };
};

// The image's own name, the reference's last path segment: "ghcr.io/team/app" → "app".
export const imageName = (repository: string): string =>
  repository.slice(repository.lastIndexOf('/') + 1);

export const imageDetailsRoute = (repository: string): string =>
  `${APP_ROUTES.IMAGE_DETAILS}?${new URLSearchParams({ [IMAGES_CONFIG.NAME_PARAM]: imageName(repository) }).toString()}`;

// Two registries can hold the same image name, so a link also carries the repository it means.
export const imageDetailsState = (repository: string): ImageDetailsState => ({ repository });

// How many newer versions the oldest running one trails; undefined when the order is unknown.
export const behindOf = (row: Pick<RepositorySummary, 'lineup'>): number | undefined =>
  row.lineup ? row.lineup.length - 1 : undefined;

// Whole days since a unix-seconds moment.
export const daysSince = (seconds: number, nowMs = Date.now()): number =>
  Math.floor((nowMs / 1000 - seconds) / IMAGES_CONFIG.SECONDS_PER_DAY);

// Whole days since the oldest running version was built (or first seen).
export const oldestDays = (
  row: Pick<RepositorySummary, 'oldestSince'>,
  nowMs = Date.now(),
): number | undefined => (row.oldestSince ? daysSince(row.oldestSince, nowMs) : undefined);

export const formatSize = (bytes: number): string =>
  `${(bytes / IMAGES_CONFIG.BYTES_PER_MB).toFixed(1)} MB`;
export const formatMemory = (bytes: number): string =>
  `${Math.round(bytes / IMAGES_CONFIG.BYTES_PER_MIB)} MiB`;
export const formatCpu = (millis: number): string => `${Math.round(millis)}m`;

export const platformOf = (version: ImageVersion): string =>
  [version.registry?.os, version.registry?.arch].filter(Boolean).join('/');

// The newest version the registry dated, which the facts header describes.
export const newestBuilt = (versions: ImageVersion[]): ImageVersion | undefined => {
  let newest: ImageVersion | undefined;
  let newestAt = 0;
  for (const version of versions) {
    const created = version.registry?.created ?? 0;
    if (created > newestAt) {
      newest = version;
      newestAt = created;
    }
  }
  return newest;
};

export const distinctSorted = (values: string[]): string[] =>
  [...new Set(values.filter(Boolean))].sort((a, b) => a.localeCompare(b));

export const pullSecretsOf = (pulls: WorkloadPull[]): string[] =>
  distinctSorted(pulls.flatMap((pull) => pull.secrets));

const isAlphanumeric = (char: string | undefined): boolean =>
  char !== undefined && ((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9'));

// A Secret's name, a DNS subdomain: lowercase letters, digits, dots and dashes, starting and
// ending with a letter or digit. Checked by hand, since the pattern backtracks (S5852).
export const isSecretName = (value: string): boolean =>
  value.length <= SECRET_NAME_MAX &&
  isAlphanumeric(value[0]) &&
  isAlphanumeric(value.at(-1)) &&
  [...value].every((char) => isAlphanumeric(char) || char === '-' || char === '.');

// Copies text and says whether it worked.
export const copyWithToast = (
  message: MessageInstance,
  text: string,
  copied: string,
  failed: string,
): void => {
  navigator.clipboard.writeText(text).then(
    () => message.success(copied),
    () => message.error(failed),
  );
};
