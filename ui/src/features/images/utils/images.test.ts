import { describe, expect, it } from 'vitest';
import {
  buildImageVersion,
  buildRegistryMeta,
  buildRepositorySummary,
} from '../../../test/factories/images';
import { IMAGE_FILTER_KEYS, SECRET_NAME_MAX } from '../constants/images';
import {
  filterRepositories,
  formatCpu,
  formatMemory,
  formatSize,
  isSecretName,
  newestBuilt,
  splitRepository,
} from './images';

describe('splitRepository', () => {
  it.each([
    ['ghcr.io/team/app', 'ghcr.io', 'team/app'],
    ['localhost:5000/app', 'localhost:5000', 'app'],
    ['localhost/app', 'localhost', 'app'],
    ['library/nginx', '', 'library/nginx'],
    ['nginx', '', 'nginx'],
  ])('splits %s', (repository, host, path) => {
    expect(splitRepository(repository)).toEqual({ host, path });
  });
});

describe('formatters', () => {
  it('writes sizes in MB, memory in MiB and CPU in millicores', () => {
    expect(formatSize(61_400_000)).toBe('61.4 MB');
    expect(formatMemory(256 * 1024 * 1024)).toBe('256 MiB');
    expect(formatCpu(117.6)).toBe('118m');
  });
});

describe('newestBuilt', () => {
  it('picks the version the registry dated last, ignoring undated ones', () => {
    const newest = buildImageVersion({ registry: buildRegistryMeta({ created: 200 }) });
    const versions = [
      buildImageVersion(),
      buildImageVersion({ registry: buildRegistryMeta({ created: undefined }) }),
      newest,
      buildImageVersion({ registry: buildRegistryMeta({ created: 100 }) }),
    ];

    expect(newestBuilt(versions)).toBe(newest);
    expect(newestBuilt([buildImageVersion()])).toBeUndefined();
  });
});

describe('isSecretName', () => {
  it.each([
    ['regcred', true],
    ['pull.ghcr-io', true],
    ['a', true],
    ['', false],
    ['-regcred', false],
    ['regcred.', false],
    ['Regcred', false],
    ['reg_cred', false],
    ['a'.repeat(SECRET_NAME_MAX), true],
    ['a'.repeat(SECRET_NAME_MAX + 1), false],
  ])('reads %j as %s', (name, valid) => {
    expect(isSecretName(name)).toBe(valid);
  });
});

describe('filterRepositories', () => {
  it('keeps only the rows an application filter names, a row without applications never', () => {
    const owned = buildRepositorySummary({
      applications: [{ name: 'storefront', displayName: '' }],
    });
    const rows = [owned, buildRepositorySummary()];

    expect(
      filterRepositories(rows, { [IMAGE_FILTER_KEYS.APPLICATION]: ['storefront'] }, ''),
    ).toEqual([owned]);
  });
});
