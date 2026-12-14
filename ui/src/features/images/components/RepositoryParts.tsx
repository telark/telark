import React from 'react';
import { Tag } from 'antd';
import { GlobalOutlined, HistoryOutlined, KeyOutlined, LinkOutlined } from '@ant-design/icons';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  MONOSPACE_CLASS,
  RADIUS,
  SPACING,
  STATUS_COLORS,
  TAG_CLASS,
  TRUNCATE_STYLE,
  getPillColor,
  withAlpha,
} from '../../../constants';
import { IMAGE_DETAIL_TEXTS, IMAGES_CONFIG, IMAGES_TEXTS as T } from '../constants/images';
import type { RepositorySummary, VersionUsage } from '../models/images';
import { formatMemory } from '../utils/images';

const BAR = IMAGES_CONFIG.REQUEST_BAR;
const PERCENT = IMAGES_CONFIG.PERCENT;

const mutedStyle: React.CSSProperties = {
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
  whiteSpace: 'nowrap',
};

const inlineIconStyle: React.CSSProperties = {
  display: 'inline-flex',
  alignItems: 'center',
  gap: SPACING.XS,
  minWidth: 0,
};

// A link inside a clickable card or row opens itself, never the card.
const stopClick = (event: React.MouseEvent) => event.stopPropagation();

// Newest, or how many newer versions it trails; nothing when the order is unknown. A list says
// Newest in plain text, the detail page as a pill.
export const BehindPill: React.FC<{ behind?: number; quietNewest?: boolean }> = ({
  behind,
  quietNewest = false,
}) => {
  if (behind === undefined) return null;
  if (behind === 0) {
    return quietNewest ? (
      <span style={mutedStyle}>{IMAGE_DETAIL_TEXTS.NEWEST}</span>
    ) : (
      <Tag>{IMAGE_DETAIL_TEXTS.NEWEST}</Tag>
    );
  }
  return (
    <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.trailing)} className={TAG_CLASS.ICON}>
      <HistoryOutlined aria-hidden />
      {IMAGE_DETAIL_TEXTS.BEHIND(behind)}
    </Tag>
  );
};

// The registry host, linked to the repository's page there.
export const RegistryHost: React.FC<{ host: string; url?: string; muted?: boolean }> = ({
  host,
  url,
  muted = false,
}) => (
  <a
    href={url}
    target="_blank"
    rel="noopener noreferrer"
    onClick={stopClick}
    title={url}
    style={{
      ...inlineIconStyle,
      fontSize: FONT_SIZE.SM,
      ...(muted ? { color: DEFAULT_COLORS.TEXT_SECONDARY } : {}),
    }}
  >
    <LinkOutlined aria-hidden />
    <span style={TRUNCATE_STYLE}>{host}</span>
  </a>
);

// The pull secrets its pods name (names only), or Public when none does.
export const PullSecretLine: React.FC<{ secrets?: string[] }> = ({ secrets = [] }) => {
  if (secrets.length === 0) {
    return (
      <span style={{ ...inlineIconStyle, ...mutedStyle }} title={T.PUBLIC_HINT}>
        <GlobalOutlined aria-hidden />
        {T.PUBLIC}
      </span>
    );
  }
  const names = secrets.join(', ');
  return (
    <span
      style={{ ...inlineIconStyle, fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_SECONDARY }}
      title={names}
    >
      <KeyOutlined aria-hidden style={{ color: DEFAULT_COLORS.TEXT_MUTED }} />
      <span className={MONOSPACE_CLASS} style={TRUNCATE_STYLE}>
        {names}
      </span>
    </span>
  );
};

const boxFill = (running: boolean, newest: boolean): string => {
  if (newest) return DEFAULT_COLORS.TEXT_PRIMARY;
  return running ? DEFAULT_COLORS.TEXT_MUTED : 'transparent';
};

const boxStyle = (running: boolean, newest: boolean): React.CSSProperties => ({
  // Off scale, kept exact: the strip's squares are 10px.
  width: 10,
  height: 10,
  flexShrink: 0,
  boxSizing: 'border-box',
  borderRadius: SPACING.XXS,
  background: boxFill(running, newest),
  border: running ? 'none' : `1px dashed ${DEFAULT_COLORS.BORDER_HOVER}`,
});

// One square per version from the oldest running (left) to the newest (dark); a dashed one runs
// nowhere. Without an order, one plain square per running version.
export const VersionStrip: React.FC<{ row: RepositorySummary }> = ({ row }) => {
  const boxes = (
    row.lineup
      ? [...row.lineup].reverse().slice(-IMAGES_CONFIG.MAX_STRIP_BOXES)
      : Array.from({ length: Math.min(row.running, IMAGES_CONFIG.MAX_STRIP_BOXES) }, () => true)
  ).map((running, offset) => ({ offset, running }));
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.S6 }}>
      <span aria-hidden style={{ display: 'inline-flex', gap: SPACING.XXS }}>
        {boxes.map(({ offset, running }) => (
          <span
            // The offset from the oldest, never reordered.
            key={offset}
            style={boxStyle(running, row.lineup !== undefined && offset === boxes.length - 1)}
          />
        ))}
      </span>
      <span style={{ fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_SECONDARY }}>
        {row.running}
      </span>
    </span>
  );
};

export const trackStyle: React.CSSProperties = {
  position: 'relative',
  height: BAR.TRACK_PX,
  borderRadius: RADIUS.PILL,
  background: withAlpha(DEFAULT_COLORS.NEUTRAL, BAR.TRACK_ALPHA),
};

// Only a limit can be hit, so a fill against a request alone stays neutral.
export const fillColor = (fill: number, limit: number): string =>
  limit > 0 && fill / limit >= IMAGES_CONFIG.USAGE_WARN_RATIO
    ? DEFAULT_COLORS.WARNING
    : DEFAULT_COLORS.NEUTRAL;

// Off scale, kept exact: a mark is a 2px line centered on its value.
export const markStyle = (left: string, color: string, overshoot: number): React.CSSProperties => ({
  position: 'absolute',
  top: -overshoot,
  bottom: -overshoot,
  left,
  width: 2,
  marginLeft: -1,
  borderRadius: 1,
  background: color,
});

// Live memory against its request: the fill is the use, the dark mark the request and the light
// one the limit, on a track a little past the largest of the three. Amber near the limit only.
export const MemoryOfRequest: React.FC<{ usage?: VersionUsage; width: number }> = ({
  usage,
  width,
}) => {
  if (!usage) return <span style={mutedStyle}>{IMAGE_DETAIL_TEXTS.USAGE.NONE}</span>;
  const used = usage.used.memoryBytes;
  const request = usage.requests.memoryBytes;
  const limit = usage.limits.memoryBytes;
  if (request === 0) {
    return (
      <span style={mutedStyle}>{IMAGE_DETAIL_TEXTS.USAGE.NO_REQUEST(formatMemory(used))}</span>
    );
  }
  const scale = Math.max(used, request, limit) * BAR.TRACK_HEADROOM;
  const at = (value: number) => `${(value / scale) * PERCENT}%`;
  return (
    <span
      title={T.MEMORY_TITLE(
        formatMemory(used),
        formatMemory(request),
        limit > 0 ? formatMemory(limit) : undefined,
      )}
      style={{ display: 'inline-flex', flexDirection: 'column', gap: SPACING.XS, width }}
    >
      <span style={mutedStyle}>
        <span style={{ color: DEFAULT_COLORS.TEXT_PRIMARY, fontWeight: FONT_WEIGHT.MEDIUM }}>
          {Math.round((used / request) * PERCENT)}%
        </span>{' '}
        {T.OF_REQUEST}
      </span>
      <span aria-hidden style={trackStyle}>
        <span
          style={{
            position: 'absolute',
            inset: 0,
            width: at(used),
            borderRadius: RADIUS.PILL,
            background: fillColor(used, limit),
          }}
        />
        {limit > 0 ? <span style={markStyle(at(limit), DEFAULT_COLORS.TEXT_MUTED, 0)} /> : null}
        <span
          style={markStyle(at(request), DEFAULT_COLORS.TEXT_SECONDARY, BAR.MARK_OVERSHOOT_PX)}
        />
      </span>
    </span>
  );
};
