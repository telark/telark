import React from 'react';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  MOTION,
  RADIUS,
  SPACING,
  TRUNCATE_STYLE,
} from '../../../../constants';
import { IMAGE_DETAIL_TEXTS, IMAGES_CONFIG } from '../../constants/images';
import type { UsageSpread } from '../../models/images';
import { formatCpu, formatMemory } from '../../utils/images';
import { fillColor, markStyle, trackStyle } from '../RepositoryParts';

const U = IMAGE_DETAIL_TEXTS.USAGE;
const BAR = IMAGES_CONFIG.REQUEST_BAR;
const mebibytes = (bytes: number) => String(Math.round(bytes / IMAGES_CONFIG.BYTES_PER_MIB));

// The column header names the unit, so a cell shows bare numbers; the request keeps CPU's "m".
const UNITS = {
  cpu: { amount: (v: number) => String(Math.round(v)), request: formatCpu, full: formatCpu },
  memory: { amount: mebibytes, request: mebibytes, full: formatMemory },
} as const;

export interface UsageMeterProps {
  kind: keyof typeof UNITS;
  // Per-container averages at the last pass; 0 means not set.
  live: number;
  request: number;
  limit: number;
  // The last day, once the version has six hours of samples.
  spread?: UsageSpread;
}

const cellStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  gap: SPACING.XS,
  minWidth: 0,
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const valueStyle: React.CSSProperties = {
  color: DEFAULT_COLORS.TEXT_PRIMARY,
  fontWeight: FONT_WEIGHT.MEDIUM,
  fontVariantNumeric: 'tabular-nums',
};

// The fill is the day's median (the live use before six hours of samples), the light tick its
// p95 and the dark notch the request, on a track that runs to the limit, or past the largest
// mark without one.
const UsageMeter: React.FC<UsageMeterProps> = ({ kind, live, request, limit, spread }) => {
  const units = UNITS[kind];
  const fill = spread?.median ?? live;
  const scale = limit || Math.max(fill, request, spread?.p95 ?? 0) * BAR.TRACK_HEADROOM;
  const at = (value: number) => `${Math.min(value / scale, 1) * IMAGES_CONFIG.PERCENT}%`;
  const title = U.DETAIL(
    spread !== undefined,
    units.full(fill),
    spread ? units.full(spread.p95) : undefined,
    request ? units.full(request) : undefined,
    limit ? units.full(limit) : undefined,
  );
  return (
    <div style={cellStyle} title={title}>
      <span style={TRUNCATE_STYLE}>
        {request > 0 ? (
          <>
            <span style={valueStyle}>{units.amount(fill)}</span>{' '}
            {U.OF_REQUEST(units.request(request))}
          </>
        ) : (
          U.NO_REQUEST(units.amount(fill))
        )}
      </span>
      {scale > 0 ? (
        <span aria-hidden style={trackStyle}>
          <span
            style={{
              position: 'absolute',
              inset: 0,
              width: at(fill),
              borderRadius: RADIUS.PILL,
              background: fillColor(fill, limit),
              transition: `width ${MOTION.BASE_MS}ms ${MOTION.EASE}`,
            }}
          />
          {spread ? <span style={markStyle(at(spread.p95), DEFAULT_COLORS.TEXT_MUTED, 0)} /> : null}
          {request > 0 ? (
            <span
              style={markStyle(at(request), DEFAULT_COLORS.TEXT_SECONDARY, BAR.MARK_OVERSHOOT_PX)}
            />
          ) : null}
        </span>
      ) : null}
    </div>
  );
};

export default UsageMeter;
