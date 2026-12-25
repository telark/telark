import React, { memo, useState } from 'react';
import { Empty } from 'antd';
import {
  CARD_LAYOUT,
  CARD_TITLE_STYLE,
  CLICK_TARGET_INSET,
  DEFAULT_COLORS,
  FONT_SIZE,
  MONOSPACE_CLASS,
  SPACING,
  TRUNCATE_STYLE,
  getCardGridColumns,
  getCardShellStyle,
} from '../../../constants';
import ClickTargetButton from '../../../components/display/buttons/ClickTargetButton';
import { useElementWidth } from '../../../hooks/layout';
import { IMAGES_CONFIG, IMAGES_TEXTS as T } from '../constants/images';
import type { RepositorySummary } from '../models/images';
import { behindOf, oldestDays, splitRepository } from '../utils/images';
import { RollupCell } from './scan/ScanCells';
import HealthChip from './HealthChip';
import { ApplicationPills } from './ImagesTable';
import { BehindPill, MemoryOfRequest, PullSecretLine, RegistryHost } from './RepositoryParts';

const SUBLINE_STYLE: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  fontSize: FONT_SIZE.MD,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const ROW_STYLE: React.CSSProperties = {
  display: 'flex',
  justifyContent: 'space-between',
  alignItems: 'center',
  gap: SPACING.SM,
  minWidth: 0,
};

// "<newest tag> newest, N running, oldest N days"; the tag only when the versions have an order.
const RunningLine: React.FC<{ row: RepositorySummary; style: React.CSSProperties }> = ({
  row,
  style,
}) => {
  if (row.running === 0) return <span style={style}>{T.NOT_RUNNING}</span>;
  return (
    <span style={style}>
      {row.newestTag ? (
        <>
          <span className={MONOSPACE_CLASS} style={{ color: DEFAULT_COLORS.TEXT_SECONDARY }}>
            {row.newestTag}
          </span>{' '}
          {T.NEWEST},{' '}
        </>
      ) : null}
      {T.RUNNING(row.running, oldestDays(row))}
    </span>
  );
};

// The "Package page" card: the registry and how far the oldest version trails, the path and its
// running versions, the applications, then memory against its request and the pull secret.
const RepositoryCard: React.FC<{
  row: RepositorySummary;
  onOpen: (row: RepositorySummary) => void;
  withScans: boolean;
}> = memo(({ row, onOpen, withScans }) => {
  const [hovered, setHovered] = useState(false);
  const { host, path } = splitRepository(row.repository);
  return (
    <div
      role="none"
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onClick={() => onOpen(row)}
      style={{
        ...getCardShellStyle(hovered),
        height: '100%',
        display: 'flex',
        flexDirection: 'column',
        gap: SPACING.MD,
      }}
    >
      <ClickTargetButton
        label={row.repository}
        inset={CLICK_TARGET_INSET.BORDER}
        borderRadius={CARD_LAYOUT.RADIUS_PX}
      />
      <div style={{ ...ROW_STYLE, minHeight: IMAGES_CONFIG.CARD_HEADER_MIN_PX }}>
        {host ? <RegistryHost host={host} url={row.registryUrl} muted /> : <span />}
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.XS }}>
          <HealthChip health={row.health} />
          <BehindPill behind={behindOf(row)} quietNewest />
        </span>
      </div>
      <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XXS, minWidth: 0 }}>
        <span style={CARD_TITLE_STYLE} title={row.repository}>
          {path}
        </span>
        <RunningLine row={row} style={SUBLINE_STYLE} />
      </div>
      {row.applications?.length ? (
        <ApplicationPills
          apps={row.applications}
          total={row.applicationsTotal}
          max={IMAGES_CONFIG.MAX_CARD_APPS}
        />
      ) : (
        <span style={SUBLINE_STYLE}>{T.NO_APPLICATION}</span>
      )}
      {withScans ? <RollupCell rollup={row.scan} /> : null}
      <div style={{ ...ROW_STYLE, marginTop: 'auto', alignItems: 'flex-end', gap: SPACING.MD }}>
        <MemoryOfRequest usage={row.usage} width={IMAGES_CONFIG.REQUEST_BAR.CARD_PX} />
        <PullSecretLine secrets={row.pullSecrets} />
      </div>
    </div>
  );
});

RepositoryCard.displayName = 'RepositoryCard';

const NO_MATCH = <Empty description={T.NO_MATCH} />;

// The cards of one page, three, two or one across as the measured width allows.
const ImageCards: React.FC<{
  rows: RepositorySummary[];
  onOpen: (row: RepositorySummary) => void;
  withScans: boolean;
}> = memo(({ rows, onOpen, withScans }) => {
  const { ref, width } = useElementWidth<HTMLDivElement>();
  if (rows.length === 0) return NO_MATCH;
  return (
    <div
      ref={ref}
      style={{
        display: 'grid',
        gridTemplateColumns: `repeat(${getCardGridColumns(width)}, minmax(0, 1fr))`,
        gap: CARD_LAYOUT.GRID_GAP_PX,
        // Every row as tall as the tallest card, so all cards share one height.
        gridAutoRows: '1fr',
        alignItems: 'stretch',
      }}
    >
      {rows.map((row) => (
        <RepositoryCard key={row.repository} row={row} onOpen={onOpen} withScans={withScans} />
      ))}
    </div>
  );
});

ImageCards.displayName = 'ImageCards';

export default ImageCards;
