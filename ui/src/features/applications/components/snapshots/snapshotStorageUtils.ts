import type { SnapshotStorageInfos } from '../../models';

/** Parse "12%" or "12 %" style strings from snapshot API. */
export function parseConsumedPercent(consumed: string): number | null {
  const m = /^(\d+(?:\.\d+)?)\s*%$/.exec(consumed.trim());
  if (!m) return null;
  const n = Number(m[1]);
  if (Number.isNaN(n)) return null;
  return Math.min(100, Math.max(0, n));
}

/** How full the volume is, snapshots and reports together. A full one can come without a percent. */
export const volumePercentUsed = ({
  totalPVCSpace,
  availableSpace,
}: Pick<SnapshotStorageInfos, 'totalPVCSpace' | 'availableSpace'>): number =>
  totalPVCSpace.mb > 0 ? 100 - (availableSpace.percent ?? 0) : 0;
