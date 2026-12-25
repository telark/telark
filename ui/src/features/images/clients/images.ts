import { Client, discoveryApiClient, exporterApiClient } from '../../../api';
import { Endpoints, HTTP_HEADERS, HTTP_STATUS } from '../../../constants';
import type { ResourceDetailsResponse } from '../../../interfaces/http';
import { IMAGES_CONFIG } from '../constants/images';
import { imageName, isNotFound, workloadLabel } from '../utils/images';
import type {
  ApplicationImages,
  ImageAppRef,
  ImageInventory,
  ImageRepository,
  NamedRepository,
  RegistryAccess,
  SecretRef,
} from '../models/images';
import type { ImageComparison } from '../models/compare';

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

// A full repository holds a slash and is read as it is. An image name is looked up in the inventory.
export const fetchNamedRepository = async (name: string): Promise<NamedRepository> => {
  if (name.includes('/')) return { repository: await fetchImageRepository(name), matches: 1 };
  const { path, method } = Endpoints.IMAGES.LIST;
  const res = await Client<ResourceDetailsResponse<ImageInventory>>(discoveryApiClient, path, {
    method,
  });
  const named = res.data.repositories.filter((row) => imageName(row.repository) === name);
  const repository = named.length === 1 ? await fetchImageRepository(named[0].repository) : null;
  return { repository, matches: named.length };
};

// The query is compareQuery's text: the two digests, the repository and, if chosen, the workload.
export const fetchImageComparison = async (query: string): Promise<ImageComparison> => {
  const { path, method } = Endpoints.IMAGES.COMPARE;
  const res = await Client<ResourceDetailsResponse<ImageComparison>>(discoveryApiClient, path, {
    method,
    params: Object.fromEntries(new URLSearchParams(query)),
  });
  return res.data;
};

export const fetchApplicationImages = async (application: string): Promise<ApplicationImages> => {
  const { path, method } = Endpoints.IMAGES.APPLICATION;
  const res = await Client<ResourceDetailsResponse<ApplicationImages>>(discoveryApiClient, path, {
    method,
    params: { [IMAGES_CONFIG.NAME_PARAM]: application },
  });
  return res.data;
};

export interface RepositoryApplication {
  app: ImageAppRef;
  // The app's workloads that run the repository, as namespace/kind/name.
  workloads: string[];
}

// The inventory names a repository's applications, and each application's containers name its
// workloads, so the detail page can group the workloads that pull the image by application.
export const fetchRepositoryApplications = async (
  repository: string,
): Promise<RepositoryApplication[]> => {
  // Without an ETag the answer is never a 304.
  const read = (await fetchImageInventory('')) as Extract<
    ImageInventoryRead,
    { kind: 'inventory' }
  >;
  const row = read.inventory.repositories.find((r) => r.repository === repository);
  const apps = row?.applications ?? [];
  // An application removed since the inventory pass has no containers left.
  const containers = await Promise.all(
    apps.map((app) =>
      fetchApplicationImages(app.name).then(
        (answer) => answer.containers,
        (error: unknown) => {
          if (isNotFound(error)) return [];
          throw error;
        },
      ),
    ),
  );
  return apps.map((app, index) => ({
    app,
    workloads: containers[index].filter((c) => c.repository === repository).map(workloadLabel),
  }));
};

export const fetchRegistryAccess = async (): Promise<RegistryAccess> => {
  const { path, method } = Endpoints.IMAGES.REGISTRY;
  const res = await Client<ResourceDetailsResponse<RegistryAccess>>(discoveryApiClient, path, {
    method,
  });
  return res.data;
};

export const fetchClusterNamespaces = async (): Promise<string[]> => {
  const { path, method } = Endpoints.NAMESPACES.GET;
  const res = await Client<ResourceDetailsResponse<string[]>>(discoveryApiClient, path, { method });
  return res.data;
};

// Sets the Secret the registry reader signs in with, or clears it with null.
export const saveRegistrySecret = async (secret: SecretRef | null): Promise<void> => {
  const { path, method } = Endpoints.GLOBALCONFIG.PATCH;
  await Client<ResourceDetailsResponse<unknown>>(exporterApiClient, path, {
    method,
    data: { images: { registrySecret: secret } },
  });
};
