import { describe, expect, it } from 'vitest';
import { Endpoints, HTTP_HEADERS } from '../../../constants';
import { describeClients, itRejectsOnServerError, mockEndpoint } from '../../../test';
import { buildImageInventory, buildImageRepository } from '../../../test/factories/images';
import { fetchImageInventory, fetchImageRepository } from './images';

const repository = buildImageRepository();

describeClients('images', [
  {
    name: 'fetchImageRepository',
    service: 'discovery',
    endpoint: Endpoints.IMAGES.REPOSITORY,
    call: () => fetchImageRepository(repository.repository),
    response: { data: repository as never },
    expected: repository,
  },
]);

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
