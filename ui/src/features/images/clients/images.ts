import { Client, discoveryApiClient } from '../../../api';
import { Endpoints, HTTP_HEADERS, HTTP_STATUS } from '../../../constants';
import type { ResourceDetailsResponse } from '../../../interfaces/http';
import { IMAGES_CONFIG } from '../constants/images';
import type { ImageInventory, ImageRepository } from '../models/images';

export type ImageInventoryRead =
  { kind: 'not-modified' } | { kind: 'inventory'; inventory: ImageInventory; etag: string };

const ACCEPTED_STATUSES: ReadonlySet<number> = new Set([
  HTTP_STATUS.SUCCESS,
  HTTP_STATUS.NOT_MODIFIED,
]);

// If-None-Match with the last ETag: a 304 keeps the inventory already shown.
export const fetchImageInventory = async (etag: string): Promise<ImageInventoryRead> => {
  const { path, method } = Endpoints.IMAGES.LIST;
  const res = await discoveryApiClient.request<ResourceDetailsResponse<ImageInventory>>({
    url: path,
    method,
    headers: etag ? { [HTTP_HEADERS.STANDARD.IF_NONE_MATCH]: etag } : undefined,
    validateStatus: (status) => ACCEPTED_STATUSES.has(status),
  });
  if (res.status === HTTP_STATUS.NOT_MODIFIED) return { kind: 'not-modified' };
  return {
    kind: 'inventory',
    inventory: res.data.data,
    etag: String(res.headers[HTTP_HEADERS.STANDARD.ETAG] ?? ''),
  };
};

export const fetchImageRepository = async (repository: string): Promise<ImageRepository> => {
  const { path, method } = Endpoints.IMAGES.REPOSITORY;
  const res = await Client<ResourceDetailsResponse<ImageRepository>>(discoveryApiClient, path, {
    method,
    params: { [IMAGES_CONFIG.NAME_PARAM]: repository },
  });
  return res.data;
};
