import { describe, expect, it } from 'vitest';
import { buildSnapshotStorage } from '../../../../test/factories/settings';
import { parseConsumedPercent, volumePercentUsed } from './snapshotStorageUtils';

describe('parseConsumedPercent', () => {
  it.each([
    ['12%', 12],
    [' 12.5 % ', 12.5],
    ['140%', 100],
    ['12', null],
    ['about 12%', null],
  ])('reads %j as %j', (consumed, expected) => {
    expect(parseConsumedPercent(consumed)).toBe(expected);
  });
});

describe('volumePercentUsed', () => {
  const space = (mb: number, percent?: number) => ({ bytes: 0, kb: 0, mb, percent });

  it.each([
    ['both kinds', buildSnapshotStorage(), 30],
    ['a full volume', buildSnapshotStorage({ availableSpace: space(0) }), 100],
    ['an unknown capacity', buildSnapshotStorage({ totalPVCSpace: space(0) }), 0],
  ])('reads %s', (_name, infos, expected) => {
    expect(volumePercentUsed(infos)).toBe(expected);
  });
});
