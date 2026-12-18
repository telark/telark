import React, { memo } from 'react';
import {
  DEFAULT_COLORS,
  HAIRLINE,
  SPACING,
  FONT_SIZE,
  LINE_HEIGHT,
  MOTION,
} from '../../../../constants';
import { CONNECTIVITY_CONSTANTS } from '../../../../constants/pages/connectivity';
import { SHARED_PAGE_CONSTANTS } from '../../../../constants/shared/pages';
import { parseConsumedPercent } from './snapshotStorageUtils';

export interface SnapshotStorageBarProps {
  /** When set (0–100), drives bar width; otherwise parses `consumedLabel`. */
  percentUsed?: number | null;
  consumedLabel?: string;
  /** Share of the volume in use (0–100) when others use it too: it drives the color, not the width. */
  volumePercentUsed?: number;
  /** Combined caption: used/total and available on one line. */
  metricsLine?: string;
}

const fillColor = (usedPct: number): string => {
  if (usedPct >= 90) return DEFAULT_COLORS.DANGER;
  return usedPct >= 75 ? CONNECTIVITY_CONSTANTS.COLORS.WARNING : DEFAULT_COLORS.SUCCESS;
};

const SnapshotStorageBar: React.FC<SnapshotStorageBarProps> = memo(
  ({ percentUsed, consumedLabel, volumePercentUsed, metricsLine }) => {
    const parsed = consumedLabel != null ? parseConsumedPercent(consumedLabel) : null;
    const pct = percentUsed ?? parsed;
    const widthPct = pct != null ? Math.min(100, Math.max(0, pct)) : 0;
    const barH = Math.max(12, SHARED_PAGE_CONSTANTS.UI.PROGRESS_BAR_HEIGHT);
    const barR = SHARED_PAGE_CONSTANTS.UI.PROGRESS_BAR_BORDER_RADIUS;
    const fill = fillColor(volumePercentUsed ?? widthPct);

    return (
      <div style={{ width: '100%', minWidth: 120 }}>
        <div
          style={{
            height: barH,
            borderRadius: barR,
            background: DEFAULT_COLORS.PAGE_BG,
            border: HAIRLINE.BORDER_SUBTLE,
            overflow: 'hidden',
          }}
        >
          <div
            style={{
              height: '100%',
              width: `${widthPct}%`,
              background: fill,
              borderRadius: barR,
              transition: `width ${MOTION.BASE_MS}ms ${MOTION.EASE}`,
            }}
          />
        </div>
        {metricsLine ? (
          <div
            style={{
              marginTop: SPACING.XS,
              fontSize: FONT_SIZE.XS,
              color: DEFAULT_COLORS.TEXT_MUTED,
              lineHeight: LINE_HEIGHT.SNUG,
            }}
          >
            {metricsLine}
          </div>
        ) : null}
      </div>
    );
  },
);

SnapshotStorageBar.displayName = 'SnapshotStorageBar';

export default SnapshotStorageBar;
