import type { ExtendedAxiosError } from '../../../api/client/normalize';
import { connectivityIssueFrom } from '../../../api/client/health-interceptor';
import { HTTP_STATUS } from '../../../constants';
import { extractErrorMessage } from '../../../utils/helpers/format';
import { IMAGE_FILTER_KEYS, IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import type { RepositorySummary, WorkloadRef } from '../models/images';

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

export const filterRepositories = (
  rows: RepositorySummary[],
  filters: Record<string, unknown>,
  search: string,
): RepositorySummary[] => {
  const query = search.trim().toLowerCase();
  const namespaces = new Set(asList(filters[IMAGE_FILTER_KEYS.NAMESPACE]));
  const moved = filters[IMAGE_FILTER_KEYS.TAG_MOVED];
  return rows.filter(
    (row) =>
      (!query || row.repository.toLowerCase().includes(query)) &&
      (namespaces.size === 0 || row.namespaces.some((ns) => namespaces.has(ns))) &&
      (!moved ||
        moved === IMAGES_TEXTS.FILTER.ANY ||
        row.tagMoved === (moved === IMAGES_TEXTS.FILTER.MOVED)),
  );
};

export const namespacesOf = (rows: RepositorySummary[]): string[] =>
  [...new Set(rows.flatMap((row) => row.namespaces))].sort((a, b) => a.localeCompare(b));
