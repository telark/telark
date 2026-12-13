import { describe, expect, it } from 'vitest';
import { Endpoints, HTTP_HEADERS } from '../../../constants';
import { describeClients, itRejectsOnServerError, mockEndpoint } from '../../../test';
import {
  buildApplicationImages,
  buildImageInventory,
  buildImageRepository,
  buildRegistryAccess,
} from '../../../test/factories/images';
import { buildImageComparison } from '../../../test/factories/compare';
import { compareQuery } from '../utils/compare';
import {
  fetchApplicationImages,
  fetchClusterNamespaces,
  fetchImageComparison,
  fetchImageInventory,
  fetchImageRepository,
  fetchRegistryAccess,
  saveRegistrySecret,
} from './images';

const repository = buildImageRepository();
const applicationImages = buildApplicationImages([]);
const access = buildRegistryAccess();
const comparison = buildImageComparison();
const SECRET = { namespace: 'payments', name: 'regcred' };

describeClients('images', [
  {
    name: 'fetchImageRepository',
    service: 'discovery',
    endpoint: Endpoints.IMAGES.REPOSITORY,
    call: () => fetchImageRepository(repository.repository),
    response: { data: repository as never },
    expected: repository,
  },
  {
    name: 'fetchApplicationImages',
    service: 'discovery',
    endpoint: Endpoints.IMAGES.APPLICATION,
    call: () => fetchApplicationImages('storefront'),
    response: { data: applicationImages as never },
    expected: applicationImages,
  },
  {
    name: 'fetchImageComparison',
    service: 'discovery',
    endpoint: Endpoints.IMAGES.COMPARE,
    call: () => fetchImageComparison('name=checkout&a=sha256%3Aa&b=sha256%3Ab'),
    response: { data: comparison as never },
    expected: comparison,
  },
  {
    name: 'fetchRegistryAccess',
    service: 'discovery',
    endpoint: Endpoints.IMAGES.REGISTRY,
    call: fetchRegistryAccess,
    response: { data: access as never },
    expected: access,
  },
  {
    name: 'fetchClusterNamespaces',
    service: 'discovery',
    endpoint: Endpoints.NAMESPACES.GET,
    call: fetchClusterNamespaces,
    response: { data: ['payments'] },
    expected: ['payments'],
  },
]);

describe('saveRegistrySecret', () => {
  it.each([
    ['sets the reference', SECRET],
    ['clears it with null', null],
  ])('%s', async (_case, secret) => {
    const save = mockEndpoint('exporter', Endpoints.GLOBALCONFIG.PATCH, { ok: true });

    await saveRegistrySecret(secret);

    expect(save.calls[0].body).toEqual({ images: { registrySecret: secret } });
  });

  itRejectsOnServerError({
    service: 'exporter',
    endpoint: Endpoints.GLOBALCONFIG.PATCH,
    call: () => saveRegistrySecret(SECRET),
  });
});

describe('fetchImageComparison', () => {
  it('sends the query it is given', async () => {
    const read = mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, { data: comparison as never });

    await fetchImageComparison(
      compareQuery(comparison.repository, comparison.a, comparison.b, 'a/b/c/d'),
    );

    const params = read.calls[0].url.searchParams;
    expect([params.get('name'), params.get('a'), params.get('b'), params.get('workload')]).toEqual([
      comparison.repository,
      comparison.a,
      comparison.b,
      'a/b/c/d',
    ]);
  });
});

describe('fetchApplicationImages', () => {
  it('sends the application as the name parameter', async () => {
    const read = mockEndpoint('discovery', Endpoints.IMAGES.APPLICATION, {
      data: applicationImages as never,
    });

    await fetchApplicationImages('storefront');

    expect(read.calls[0].url.searchParams.get('name')).toBe('storefront');
  });
});

describe('fetchImageRepository', () => {
  it('sends the repository as the name parameter', async () => {
    const read = mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: repository as never,
    });

    await fetchImageRepository('docker.io/library/nginx');

    expect(read.calls[0].url.searchParams.get('name')).toBe('docker.io/library/nginx');
  });
});

describe('fetchImageInventory', () => {
  const inventory = buildImageInventory([]);

  it('returns the inventory and its ETag, with no If-None-Match on a first read', async () => {
    const list = mockEndpoint(
      'discovery',
      Endpoints.IMAGES.LIST,
      { data: inventory as never },
      { headers: { [HTTP_HEADERS.STANDARD.ETAG]: 'tag-1' } },
    );

    await expect(fetchImageInventory('')).resolves.toEqual({
      kind: 'inventory',
      inventory,
      etag: 'tag-1',
    });
    expect(list.calls[0].headers.get(HTTP_HEADERS.STANDARD.IF_NONE_MATCH)).toBeNull();
  });

  it('reads an answer without an ETag as an empty one', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.LIST, { data: inventory as never });

    await expect(fetchImageInventory('')).resolves.toMatchObject({ etag: '' });
  });

  it('sends the last ETag and reports a 304 as not modified', async () => {
    const list = mockEndpoint('discovery', Endpoints.IMAGES.LIST, {}, { status: 304 });

    await expect(fetchImageInventory('tag-1')).resolves.toEqual({ kind: 'not-modified' });
    expect(list.calls[0].headers.get(HTTP_HEADERS.STANDARD.IF_NONE_MATCH)).toBe('tag-1');
  });

  itRejectsOnServerError({
    service: 'discovery',
    endpoint: Endpoints.IMAGES.LIST,
    call: () => fetchImageInventory(''),
  });
});
