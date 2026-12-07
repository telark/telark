import React, { memo, useMemo } from 'react';
import { Empty, Tag, Tooltip } from 'antd';
import {
  CARD_MORE_LABEL,
  CARD_TAG_ROW_STYLE,
  KEYBOARD_TOOLTIP_TRIGGER,
  SPACING,
  STATUS_COLORS,
  TAG_CLASS,
  TOOLTIP_TEXT_BUTTON,
  TRUNCATE_STYLE,
  getPillColor,
} from '../../../constants';
import CardTagList from '../../../components/display/card/CardTagList';
import { DateAndAge } from '../../../components/display/details';
import DataTable from '../../../components/display/table/DataTable';
import { useElementWidth } from '../../../hooks/layout';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG } from '../constants/images';
import type { ImageVersion, WorkloadRef } from '../models/images';
import { isoFromUnix } from '../utils/images';
import DigestText from './DigestText';
import { TagMovedPill } from './ImagesTable';
import {
  buildFittedColumns,
  fittingColumns,
  TABLE_CONTAINER_STYLE,
  type ColumnSpec,
} from './plainColumn';

const C = T.COLUMNS;
const W = IMAGES_CONFIG.VERSION_COLUMN_WIDTHS;
const rowKey = (version: ImageVersion) => version.digest;
const EMPTY = <Empty description={T.VERSIONS_EMPTY} />;
const inlineRow: React.CSSProperties = { ...CARD_TAG_ROW_STYLE, alignItems: 'center' };

// The column takes the room the others leave: the name (width 0, so it never widens the table)
// ellipsizes in it and the "+N" pill keeps its full width.
const workloadsCellStyle: React.CSSProperties = {
  ...inlineRow,
  flexWrap: 'nowrap',
  gap: SPACING.XS,
  minWidth: IMAGES_CONFIG.WORKLOAD_CELL_MIN_PX,
};
const workloadNameStyle: React.CSSProperties = { ...TRUNCATE_STYLE, width: 0, flexGrow: 1 };

const refLabel = (ref: WorkloadRef): string =>
  T.WORKLOAD_REF(ref.namespace, ref.kind, ref.name, ref.container);

// The first workload, then one "+N" whose tooltip names the rest the record keeps (at most 20)
// and how many it left out.
const WorkloadsCell: React.FC<{ version: ImageVersion }> = ({ version }) => {
  const [first, ...rest] = version.workloads;
  if (!first) return null;
  const hidden = version.workloadsTotal - 1;
  const leftOut = version.workloadsTotal - version.workloads.length;
  const tooltip = [...rest.map(refLabel), ...(leftOut > 0 ? [T.WORKLOADS_MORE(leftOut)] : [])];
  return (
    <span style={workloadsCellStyle}>
      <span style={workloadNameStyle} title={refLabel(first)}>
        {refLabel(first)}
      </span>
      {hidden > 0 ? (
        <Tooltip title={tooltip.join(', ')} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
          <button
            type="button"
            aria-label={tooltip.join(', ')}
            style={{ ...TOOLTIP_TEXT_BUTTON, display: 'inline-flex', flexShrink: 0 }}
          >
            <Tag className={`${TAG_CLASS.XSMALL} ${TAG_CLASS.AS_IS}`}>
              {CARD_MORE_LABEL(hidden)}
            </Tag>
          </button>
        </Tooltip>
      ) : null}
    </span>
  );
};

const TagsCell: React.FC<{ version: ImageVersion }> = ({ version }) => (
  <span style={inlineRow}>
    {version.tags.length > 0 ? (
      <CardTagList tags={version.tags} max={IMAGES_CONFIG.MAX_VERSION_TAGS} />
    ) : (
      <Tag className={TAG_CLASS.AS_IS}>{T.NO_TAG}</Tag>
    )}
    {version.tagMoved ? <TagMovedPill /> : null}
  </span>
);

const DigestCell: React.FC<{ version: ImageVersion }> = ({ version }) => (
  <span style={inlineRow}>
    <DigestText digest={version.digest} />
    {version.local ? (
      <Tooltip title={T.LOCAL_TOOLTIP} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
        <button type="button" aria-label={T.LOCAL_TOOLTIP} style={TOOLTIP_TEXT_BUTTON}>
          <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.local)}>{T.LOCAL}</Tag>
        </button>
      </Tooltip>
    ) : null}
  </span>
);

type ColumnKey = keyof typeof W;

const SPECS: ColumnSpec<ImageVersion, ColumnKey>[] = [
  { key: 'TAGS', label: C.TAGS, render: (v) => <TagsCell version={v} /> },
  { key: 'DIGEST', label: C.DIGEST, render: (v) => <DigestCell version={v} /> },
  {
    key: 'LAST_SEEN',
    label: C.LAST_SEEN,
    render: (v) =>
      v.running ? (
        <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.running)}>{T.RUNNING}</Tag>
      ) : (
        <DateAndAge date={isoFromUnix(v.lastSeen)} />
      ),
  },
  {
    key: 'FIRST_SEEN',
    label: C.FIRST_SEEN,
    render: (v) => <DateAndAge date={isoFromUnix(v.firstSeen)} />,
  },
  { key: 'PODS', label: C.PODS, render: (v) => v.pods },
  { key: 'RESTARTS', label: C.RESTARTS, render: (v) => v.restarts },
  { key: 'OOM_KILLS', label: C.OOM_KILLS, render: (v) => v.oomKills },
  { key: 'WORKLOADS', label: C.WORKLOADS, render: (v) => <WorkloadsCell version={v} /> },
];

// Most important first; the last ones drop out first when the table runs out of room.
const REQUIRED_COLUMNS: ColumnKey[] = ['TAGS', 'DIGEST', 'LAST_SEEN', 'WORKLOADS'];
const OPTIONAL_COLUMNS: ColumnKey[] = ['PODS', 'RESTARTS', 'OOM_KILLS', 'FIRST_SEEN'];

const VersionsTable: React.FC<{ versions: ImageVersion[] }> = memo(({ versions }) => {
  const { ref, width } = useElementWidth<HTMLDivElement>();
  const columns = useMemo(
    () =>
      buildFittedColumns(
        SPECS,
        fittingColumns(width, W, REQUIRED_COLUMNS, OPTIONAL_COLUMNS),
        W,
        'WORKLOADS',
      ),
    [width],
  );
  return (
    <div ref={ref}>
      <DataTable<ImageVersion>
        columns={columns}
        data={versions}
        rowKey={rowKey}
        className="app-table"
        empty={EMPTY}
        containerStyle={TABLE_CONTAINER_STYLE}
      />
    </div>
  );
});

VersionsTable.displayName = 'VersionsTable';

export default VersionsTable;
