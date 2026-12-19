import React from 'react';
import { Tag, type TableColumnType } from 'antd';
import {
  CARD_TAG_ROW_STYLE,
  DEFAULT_COLORS,
  EMPTY_VALUE,
  FONT_SIZE,
  FONT_WEIGHT,
  MONOSPACE_CLASS,
  SPACING,
  STATUS_COLORS,
  TRUNCATE_STYLE,
  getPillColor,
} from '../../../constants';
import CardTagList from '../../../components/display/card/CardTagList';
import { generateColumn } from '../../../components/display/table/utils';
import type { GenerateColumnCtx } from '../../../interfaces/layout/table';
import type { SortFieldConfig } from '../../../utils/layout/sort';
import { IMAGE_SORT_KEYS as K, IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import type { ImageAppRef, RepositorySummary } from '../models/images';
import { appLabel, applicationRoute, behindOf, splitRepository } from '../utils/images';
import { severityOrder } from '../utils/scan';
import { RollupCell } from './scan/ScanCells';
import HealthChip from './HealthChip';
import {
  BehindPill,
  MemoryOfRequest,
  PullSecretLine,
  RegistryHost,
  VersionStrip,
} from './RepositoryParts';

type ColumnKey = keyof typeof IMAGES_CONFIG.COLUMN_WIDTHS;

const W = IMAGES_CONFIG.COLUMN_WIDTHS;
const C = IMAGES_TEXTS.COLUMNS;
// Most important first; the last ones drop out first when the table runs out of room.
const OPTIONAL_COLUMNS: ColumnKey[] = [
  'APPLICATIONS',
  'VULNERABILITIES',
  'MEMORY',
  'OLDEST_TRAILS',
  'PULL_SECRET',
  'PODS',
];
const REQUIRED_WIDTH = W.REPOSITORY + W.VERSIONS;
// A row the order can't rank sorts as trailing nothing.
const NO_ORDER = -1;

export const IMAGE_SORT_FIELDS: SortFieldConfig<RepositorySummary>[] = [
  { key: K.REPOSITORY, type: 'string' },
  { key: K.VERSIONS, type: 'number' },
  { key: K.OLDEST_TRAILS, type: 'number', getValue: (r) => behindOf(r) ?? NO_ORDER },
  { key: K.PODS, type: 'number' },
  { key: K.VULNERABILITIES, type: 'number', getValue: (r) => severityOrder(r.scan) },
];

// Health shows only once a row has a score, and then last, so the mock's columns keep their room.
export const fittingImageColumns = (
  available: number,
  withHealth = false,
  withScans = false,
): Set<ColumnKey> => {
  const fitting = new Set<ColumnKey>(['REPOSITORY', 'VERSIONS']);
  let used = REQUIRED_WIDTH;
  const optional = OPTIONAL_COLUMNS.filter((key) => withScans || key !== 'VULNERABILITIES');
  for (const key of withHealth ? [...optional, 'HEALTH' as const] : optional) {
    used += W[key];
    if (available > 0 && used > available) break;
    fitting.add(key);
  }
  return fitting;
};

// Width 0 keeps the name out of the max-content measure, so it never widens the table.
const repositoryStyle: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  display: 'block',
  width: 0,
  minWidth: `max(100%, ${IMAGES_CONFIG.REPOSITORY_MIN_PX}px)`,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
  fontWeight: FONT_WEIGHT.MEDIUM,
};

const stackStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  alignItems: 'flex-start',
  gap: SPACING.XXS,
  minWidth: 0,
};

const mutedStyle: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

// The "+N" button opens its tooltip, never the row under it. The space beside the pills is the row's.
const stopButtonClick = (event: React.MouseEvent<HTMLElement>) => {
  if ((event.target as Element).closest('button')) event.stopPropagation();
};

export const TagMovedPill: React.FC = () => (
  <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.tagMoved)}>{IMAGES_TEXTS.TAG_MOVED}</Tag>
);

// Each application linked to its page, then one "+N" for the rest the row counts.
export const ApplicationPills: React.FC<{
  apps: ImageAppRef[];
  total?: number;
  max: number;
}> = ({ apps, total = apps.length, max }) => {
  return (
    <span role="none" style={CARD_TAG_ROW_STYLE} onClick={stopButtonClick}>
      <CardTagList
        tags={apps.map(appLabel)}
        max={max}
        total={total}
        linkOf={(index) => applicationRoute(apps[index].name)}
      />
    </span>
  );
};

interface ColumnSpec {
  key: ColumnKey;
  sortKey?: string;
  render: (row: RepositorySummary) => React.ReactNode;
}

// The path, then its registry host linked to the repository's page there.
const RepositoryCell: React.FC<{ row: RepositorySummary }> = ({ row }) => {
  const { host, path } = splitRepository(row.repository);
  return (
    <span style={stackStyle}>
      <span style={repositoryStyle} title={row.repository}>
        {path}
      </span>
      {host ? <RegistryHost host={host} url={row.registryUrl} /> : null}
    </span>
  );
};

const VersionsCell: React.FC<{ row: RepositorySummary }> = ({ row }) => {
  if (row.running === 0) return <span style={mutedStyle}>{IMAGES_TEXTS.NOT_RUNNING}</span>;
  return (
    <span style={stackStyle}>
      <VersionStrip row={row} />
      {row.newestTag ? (
        <span style={mutedStyle}>
          {IMAGES_TEXTS.NEWEST}{' '}
          <span className={MONOSPACE_CLASS} style={{ color: DEFAULT_COLORS.TEXT_SECONDARY }}>
            {row.newestTag}
          </span>
        </span>
      ) : null}
    </span>
  );
};

const SPECS: ColumnSpec[] = [
  { key: 'REPOSITORY', sortKey: K.REPOSITORY, render: (r) => <RepositoryCell row={r} /> },
  { key: 'VERSIONS', sortKey: K.VERSIONS, render: (r) => <VersionsCell row={r} /> },
  {
    key: 'VULNERABILITIES',
    sortKey: K.VULNERABILITIES,
    render: (r) => <RollupCell rollup={r.scan} />,
  },
  {
    key: 'OLDEST_TRAILS',
    sortKey: K.OLDEST_TRAILS,
    render: (r) =>
      behindOf(r) === undefined ? EMPTY_VALUE : <BehindPill behind={behindOf(r)} quietNewest />,
  },
  {
    key: 'APPLICATIONS',
    render: (r) =>
      r.applications?.length ? (
        <ApplicationPills
          apps={r.applications}
          total={r.applicationsTotal}
          max={IMAGES_CONFIG.MAX_LIST_APPS}
        />
      ) : (
        EMPTY_VALUE
      ),
  },
  { key: 'PODS', sortKey: K.PODS, render: (r) => r.pods },
  {
    key: 'MEMORY',
    render: (r) => <MemoryOfRequest usage={r.usage} width={IMAGES_CONFIG.REQUEST_BAR.LEDGER_PX} />,
  },
  { key: 'PULL_SECRET', render: (r) => <PullSecretLine secrets={r.pullSecrets} /> },
  { key: 'HEALTH', render: (r) => <HealthChip health={r.health} /> },
];

export const buildImageColumns = (
  ctx: GenerateColumnCtx,
  visible: Set<ColumnKey>,
): TableColumnType<RepositorySummary>[] =>
  SPECS.filter((spec) => visible.has(spec.key)).map(({ key, sortKey, render }) =>
    generateColumn<unknown, RepositorySummary>(
      {
        key: sortKey ?? key,
        label: C[key],
        align: 'left',
        width: key === 'REPOSITORY' ? undefined : W[key],
        sortable: sortKey !== undefined,
        render: (_, row) => render(row),
      },
      ctx,
    ),
  );
