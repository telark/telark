import React from 'react';
import { Tag, type TableColumnType } from 'antd';
import {
  CARD_TAG_ROW_STYLE,
  DEFAULT_COLORS,
  EMPTY_VALUE,
  FONT_WEIGHT,
  STATUS_COLORS,
  TRUNCATE_STYLE,
  getPillColor,
} from '../../../constants';
import CardTagList from '../../../components/display/card/CardTagList';
import { DateAndAge } from '../../../components/display/details';
import { generateColumn } from '../../../components/display/table/utils';
import type { GenerateColumnCtx } from '../../../interfaces/layout/table';
import type { SortFieldConfig } from '../../../utils/layout/sort';
import { IMAGE_SORT_KEYS as K, IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import type { RepositorySummary } from '../models/images';
import { isoFromUnix } from '../utils/images';

type ColumnKey = keyof typeof IMAGES_CONFIG.COLUMN_WIDTHS;

const W = IMAGES_CONFIG.COLUMN_WIDTHS;
const C = IMAGES_TEXTS.COLUMNS;
// Most important first; the last ones drop out first when the table runs out of room.
const OPTIONAL_COLUMNS: ColumnKey[] = [
  'VERSIONS',
  'WORKLOADS',
  'PODS',
  'RESTARTS',
  'OOM_KILLS',
  'NAMESPACES',
];
const REQUIRED_WIDTH = W.REPOSITORY + W.TAGS + W.TAG_MOVED + W.LAST_CHANGE;

export const IMAGE_SORT_FIELDS: SortFieldConfig<RepositorySummary>[] = [
  { key: K.REPOSITORY, type: 'string' },
  { key: K.VERSIONS, type: 'number' },
  { key: K.WORKLOADS, type: 'number' },
  { key: K.PODS, type: 'number' },
  { key: K.RESTARTS, type: 'number' },
  { key: K.OOM_KILLS, type: 'number' },
  { key: K.TAG_MOVED, type: 'number', getValue: (r) => Number(r.tagMoved) },
  { key: K.LAST_CHANGE, type: 'number' },
];

export const fittingImageColumns = (available: number): Set<ColumnKey> => {
  const fitting = new Set<ColumnKey>(['REPOSITORY', 'TAGS', 'TAG_MOVED', 'LAST_CHANGE']);
  let used = REQUIRED_WIDTH;
  for (const key of OPTIONAL_COLUMNS) {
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

// The "+N" tag opens its tooltip, never the row under it.
const stopRowClick = (event: React.MouseEvent) => event.stopPropagation();

export const TagMovedPill: React.FC = () => (
  <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.tagMoved)}>{IMAGES_TEXTS.TAG_MOVED}</Tag>
);

interface ColumnSpec {
  key: ColumnKey;
  sortKey?: string;
  render: (row: RepositorySummary) => React.ReactNode;
}

const SPECS: ColumnSpec[] = [
  {
    key: 'REPOSITORY',
    sortKey: K.REPOSITORY,
    render: (r) => (
      <span style={repositoryStyle} title={r.repository}>
        {r.repository}
      </span>
    ),
  },
  { key: 'VERSIONS', sortKey: K.VERSIONS, render: (r) => r.versions },
  {
    key: 'TAGS',
    render: (r) =>
      r.tags.length > 0 ? (
        <span role="none" style={CARD_TAG_ROW_STYLE} onClick={stopRowClick}>
          <CardTagList tags={r.tags} max={IMAGES_CONFIG.MAX_LIST_TAGS} />
        </span>
      ) : (
        EMPTY_VALUE
      ),
  },
  { key: 'WORKLOADS', sortKey: K.WORKLOADS, render: (r) => r.workloads },
  { key: 'PODS', sortKey: K.PODS, render: (r) => r.pods },
  {
    key: 'NAMESPACES',
    render: (r) => {
      const names = r.namespaces.join(', ');
      return (
        <span style={{ ...TRUNCATE_STYLE, display: 'block', maxWidth: W.NAMESPACES }} title={names}>
          {names}
        </span>
      );
    },
  },
  { key: 'RESTARTS', sortKey: K.RESTARTS, render: (r) => r.restarts },
  { key: 'OOM_KILLS', sortKey: K.OOM_KILLS, render: (r) => r.oomKills },
  {
    key: 'TAG_MOVED',
    sortKey: K.TAG_MOVED,
    render: (r) => (r.tagMoved ? <TagMovedPill /> : null),
  },
  {
    key: 'LAST_CHANGE',
    sortKey: K.LAST_CHANGE,
    render: (r) =>
      r.lastChangedAt > 0 ? <DateAndAge date={isoFromUnix(r.lastChangedAt)} /> : EMPTY_VALUE,
  },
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
