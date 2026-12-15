import { Client, discoveryApiClient, exporterApiClient } from '../../../api';
import { Endpoints } from '../../../constants';
import type { ResourceDetailsResponse } from '../../../interfaces/http';
import { SCAN_CONFIG } from '../constants/scan';
import type { ScanDiff, ScanFindingsPage, ScanningSettings } from '../models/scan';

const findingsAt = async (query: string, offset: number): Promise<ScanFindingsPage> => {
  const { path, method } = Endpoints.IMAGES.SCAN_FINDINGS;
  const res = await Client<ResourceDetailsResponse<ScanFindingsPage>>(discoveryApiClient, path, {
    method,
    params: {
      ...Object.fromEntries(new URLSearchParams(query)),
      limit: SCAN_CONFIG.MAX_READ,
      offset,
    },
  });
  return res.data;
};

// Every finding of one version: the table filters and searches the whole set, and discovery
// answers at most MAX_READ at a time.
export const fetchFindings = async (query: string): Promise<ScanFindingsPage> => {
  const first = await findingsAt(query, 0);
  const more = Math.max(0, Math.ceil(first.total / SCAN_CONFIG.MAX_READ) - 1);
  const rest = await Promise.all(
    Array.from({ length: more }, (_, i) => findingsAt(query, (i + 1) * SCAN_CONFIG.MAX_READ)),
  );
  return { ...first, items: [first, ...rest].flatMap((page) => page.items) };
};

export const fetchScanDiff = async (query: string): Promise<ScanDiff> => {
  const { path, method } = Endpoints.IMAGES.SCAN_DIFF;
  const res = await Client<ResourceDetailsResponse<ScanDiff>>(discoveryApiClient, path, {
    method,
    params: Object.fromEntries(new URLSearchParams(query)),
  });
  return res.data;
};

export const requestScan = async (repository: string, digest: string): Promise<void> => {
  const { path, method } = Endpoints.IMAGES.SCAN;
  await Client<unknown>(discoveryApiClient, path, { method, data: { repository, digest } });
};

export const saveScanning = async (scanning: Partial<ScanningSettings>): Promise<void> => {
  const { path, method } = Endpoints.GLOBALCONFIG.PATCH;
  await Client<ResourceDetailsResponse<unknown>>(exporterApiClient, path, {
    method,
    data: { images: { scanning } },
  });
};
