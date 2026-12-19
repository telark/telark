import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { DEFAULT_COLORS } from '../../../../constants';
import SnapshotStorageBar from './SnapshotStorageBar';

describe('SnapshotStorageBar', () => {
  it.each([
    ['its own share', undefined, DEFAULT_COLORS.SUCCESS],
    ['a shared volume that is nearly full', 95, DEFAULT_COLORS.DANGER],
  ])('takes its color from %s and its width from its own share', (_name, volume, color) => {
    const view = renderToStaticMarkup(
      <SnapshotStorageBar percentUsed={5} volumePercentUsed={volume} />,
    );

    expect(view).toContain(`width:5%;background:${color}`);
  });
});
