import React, { memo, useMemo, useState } from 'react';
import { Button, Empty, Tag, Tooltip, type TableProps } from 'antd';
import { CloseCircleFilled, SwapOutlined } from '@ant-design/icons';
import {
  CARD_MORE_LABEL,
  CARD_TAG_ROW_STYLE,
  DEFAULT_COLORS,
  FONT_SIZE,
  KEYBOARD_TOOLTIP_TRIGGER,
  LINE_HEIGHT,
  MONOSPACE_CLASS,
  SPACING,
  STATUS_COLORS,
  TAG_CLASS,
  TIME_FORMATS,
  TOOLTIP_TEXT_BUTTON,
  TRUNCATE_STYLE,
  getPillColor,
} from '../../../../constants';
import { LIST_PAGE } from '../../../../constants/shared/pages';
import { DateAndAge } from '../../../../components/display/details';
import DataTable from '../../../../components/display/table/DataTable';
import { useElementWidth } from '../../../../hooks/layout';
import { formatDateTime } from '../../../../utils/shared/time';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG } from '../../constants/images';
import type { ImageVersion, WorkloadRef } from '../../models/images';
import { defaultPair, versionLabel } from '../../utils/compare';
import { daysSince, formatSize, isoFromUnix, platformOf } from '../../utils/images';
import DigestText from '../DigestText';
import { ApplicationPills, TagMovedPill } from '../ImagesTable';
import { buildFittedColumns, fittingColumns, TABLE_CONTAINER_STYLE } from '../plainColumn';
import type { ColumnSpec } from '../plainColumn';
import { ScanCell } from '../scan/ScanCells';
import { BehindPill } from '../RepositoryParts';
import UsageMeter from './UsageMeter';

const C = T.VERSION_COLUMNS;
const W = IMAGES_CONFIG.VERSION_COLUMN_WIDTHS;
const PICKS = IMAGES_CONFIG.COMPARE_PICKS;
const EMPTY = <Empty description={T.VERSIONS_EMPTY} />;
const rowKey = (version: ImageVersion) => version.digest;

type ColumnKey = keyof typeof W;

const stackStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  gap: SPACING.XXS,
  minWidth: 0,
};
const inlineRow: React.CSSProperties = { ...CARD_TAG_ROW_STYLE, alignItems: 'center' };
const mutedText: React.CSSProperties = { fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_MUTED };
const mutedLine: React.CSSProperties = { ...TRUNCATE_STYLE, ...mutedText };
// Width 0 keeps a long name out of the table's measure, so it never widens its column.
const growingName: React.CSSProperties = { ...TRUNCATE_STYLE, width: 0, flexGrow: 1 };
const noteStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.MD,
  lineHeight: LINE_HEIGHT.BASE,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const refLabel = (ref: WorkloadRef): string =>
  T.WORKLOAD_REF(ref.namespace, ref.kind, ref.name, ref.container);

const LocalPill: React.FC = () => (
  <Tooltip title={T.LOCAL_TOOLTIP} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
    <button type="button" aria-label={T.LOCAL_TOOLTIP} style={TOOLTIP_TEXT_BUTTON}>
      <Tag color={getPillColor(STATUS_COLORS.IMAGE_MARKER.local)}>{T.LOCAL}</Tag>
    </button>
  </Tooltip>
);

// Its tags in mono, its markers, the digest, then the platform and revision the registry read.
const TagCell: React.FC<{ version: ImageVersion }> = ({ version }) => {
  const tags = version.tags.join(', ');
  const registry = version.registry;
  const platform = [platformOf(version), registry?.revision ? T.REVISION(registry.revision) : '']
    .filter(Boolean)
    .join(', ');
  return (
    <span style={stackStyle}>
      <span style={{ ...inlineRow, flexWrap: 'nowrap' }}>
        {tags ? (
          <span className={MONOSPACE_CLASS} style={TRUNCATE_STYLE} title={tags}>
            {tags}
          </span>
        ) : (
          <Tag className={TAG_CLASS.AS_IS}>{T.NO_TAG}</Tag>
        )}
        {version.tagMoved ? <TagMovedPill /> : null}
        {version.local ? <LocalPill /> : null}
      </span>
      <DigestText digest={version.digest} />
      {platform ? (
        <span style={mutedLine} title={platform}>
          {platform}
        </span>
      ) : null}
    </span>
  );
};

const firstSeen = (version: ImageVersion) => (
  <span style={mutedLine}>
    {T.FIRST_SEEN_PREFIX} <DateAndAge date={isoFromUnix(version.firstSeen)} />
  </span>
);

// Why the registry gave no build date, over when the version was first seen.
const Unread: React.FC<{ version: ImageVersion; reason?: string }> = ({ version, reason }) => (
  <span style={stackStyle}>
    {reason ? (
      <span style={{ ...inlineRow, fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_SECONDARY }}>
        <CloseCircleFilled aria-hidden style={{ color: DEFAULT_COLORS.DANGER }} />
        {T.READ_FAILED(reason)}
      </span>
    ) : (
      <span style={mutedLine}>{T.NOT_READ}</span>
    )}
    {firstSeen(version)}
  </span>
);

// The build date, then its age and size; first seen until the registry dates it.
const BuiltCell: React.FC<{ version: ImageVersion }> = ({ version }) => {
  const registry = version.registry;
  if (!registry) return <Unread version={version} />;
  if (registry.state !== 'ok') {
    return <Unread version={version} reason={T.READ_FAILURES[registry.state]} />;
  }
  const size = registry.sizeBytes ? formatSize(registry.sizeBytes) : undefined;
  if (!registry.created) {
    return (
      <span style={stackStyle}>
        {firstSeen(version)}
        {size ? <span style={mutedLine}>{size}</span> : null}
      </span>
    );
  }
  const created = isoFromUnix(registry.created);
  return (
    <span style={stackStyle} title={formatDateTime(created)}>
      <span>{formatDateTime(created, TIME_FORMATS.SHORT)}</span>
      <span style={mutedLine}>{T.BUILT_AGE(T.AGE(daysSince(registry.created)), size)}</span>
    </span>
  );
};

// The first workload, then one "+N" whose tooltip names the rest the record keeps (at most 20)
// and how many it left out.
const Workloads: React.FC<{ version: ImageVersion }> = ({ version }) => {
  const [first, ...rest] = version.workloads;
  if (!first) return null;
  const hidden = version.workloadsTotal - 1;
  const leftOut = version.workloadsTotal - version.workloads.length;
  const tooltip = [...rest.map(refLabel), ...(leftOut > 0 ? [T.WORKLOADS_MORE(leftOut)] : [])];
  return (
    <span style={{ ...inlineRow, flexWrap: 'nowrap', gap: SPACING.XS }}>
      <span style={growingName} title={refLabel(first)}>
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

// Its applications (its first workload when none owns it), then its pods and workloads, or when
// it last ran.
const RunningInCell: React.FC<{ version: ImageVersion }> = ({ version }) => (
  <span style={stackStyle}>
    {version.applications?.length ? (
      <ApplicationPills
        apps={version.applications}
        total={version.applicationsTotal}
        max={IMAGES_CONFIG.MAX_LIST_APPS}
      />
    ) : (
      <Workloads version={version} />
    )}
    {version.running ? (
      <span style={mutedLine}>{T.RUNNING_STATS(version.pods, version.workloadsTotal)}</span>
    ) : (
      <span style={mutedLine}>
        {T.LAST_SEEN_PREFIX} <DateAndAge date={isoFromUnix(version.lastSeen)} />
      </span>
    )}
  </span>
);

const usageCell = (version: ImageVersion, kind: 'cpu' | 'memory') => {
  const spread = version.health?.[kind];
  const usage = version.usage;
  if (!usage && !spread) return <span style={mutedLine}>{T.USAGE.NONE}</span>;
  const field = kind === 'cpu' ? 'cpuMillis' : 'memoryBytes';
  return (
    <UsageMeter
      kind={kind}
      live={usage?.used[field] ?? 0}
      request={usage?.requests[field] ?? 0}
      limit={usage?.limits[field] ?? 0}
      spread={spread}
    />
  );
};

const SPECS: ColumnSpec<ImageVersion, ColumnKey>[] = [
  { key: 'TAG', label: C.TAG, render: (v) => <TagCell version={v} /> },
  { key: 'BUILT', label: C.BUILT, render: (v) => <BuiltCell version={v} /> },
  { key: 'TRAILS', label: C.TRAILS, render: (v) => <BehindPill behind={v.behind} quietNewest /> },
  { key: 'RUNNING_IN', label: C.RUNNING_IN, render: (v) => <RunningInCell version={v} /> },
  { key: 'VULNERABILITIES', label: C.VULNERABILITIES, render: (v) => <ScanCell scan={v.scan} /> },
  { key: 'CPU', label: C.CPU, render: (v) => usageCell(v, 'cpu') },
  { key: 'MEMORY', label: C.MEMORY, render: (v) => usageCell(v, 'memory') },
  {
    key: 'RESTARTS',
    label: C.RESTARTS,
    render: (v) => (
      <span style={{ fontVariantNumeric: 'tabular-nums' }}>
        {v.restarts}
        {v.oomKills > 0 ? <span style={mutedText}> {T.OOM_KILLS(v.oomKills)}</span> : null}
      </span>
    ),
  },
];

const REQUIRED_COLUMNS: ColumnKey[] = ['TAG', 'BUILT', 'RUNNING_IN'];
// Most important first; the last ones drop out first when the table runs out of room. Trails
// says nothing when the order is unknown.
const optionalColumns = (orderKnown: boolean, withScans: boolean): ColumnKey[] => [
  ...(orderKnown ? (['TRAILS'] as const) : []),
  ...(withScans ? (['VULNERABILITIES'] as const) : []),
  'MEMORY',
  'CPU',
  'RESTARTS',
];

// The two newest versions start picked, as the Compare tab would pick them.
const initialPicks = (versions: ImageVersion[], orderKnown: boolean): string[] => {
  const pair = defaultPair(versions, orderKnown);
  return pair ? [versions[pair.b].digest, versions[pair.a].digest] : [];
};

// A third pick replaces the earliest one, so two stay picked.
const nextPicks = (previous: string[], keys: React.Key[]): string[] => {
  const chosen = keys.map(String);
  const kept = previous.filter((digest) => chosen.includes(digest));
  const added = chosen.filter((digest) => !previous.includes(digest));
  return [...kept, ...added].slice(-PICKS);
};

export interface VersionRowsProps {
  versions: ImageVersion[];
  orderKnown: boolean;
  withScans?: boolean;
  // The two picked digests, in the table's order.
  onCompare: (digests: string[]) => void;
}

// Each version on one row, in the order discovery sent (newest first when the order is known),
// with two picked for Compare. With fewer than two there is nothing to compare, so neither the
// picks nor the button render.
const VersionRows: React.FC<VersionRowsProps> = memo(
  ({ versions, orderKnown, withScans = false, onCompare }) => {
    const { ref, width } = useElementWidth<HTMLDivElement>();
    const [picks, setPicks] = useState(() => initialPicks(versions, orderKnown));
    const comparable = versions.length >= PICKS;
    const picked = versions.filter((v) => picks.includes(v.digest)).map((v) => v.digest);
    const ready = picked.length === PICKS;
    const columns = useMemo(
      () =>
        buildFittedColumns(
          SPECS,
          fittingColumns(
            width - (comparable ? LIST_PAGE.TABLE_SELECTION_COLUMN_WIDTH_PX : 0),
            W,
            REQUIRED_COLUMNS,
            optionalColumns(orderKnown, withScans),
          ),
          W,
          'RUNNING_IN',
        ),
      [width, orderKnown, comparable, withScans],
    );
    const tableProps = useMemo<TableProps<ImageVersion>>(
      () =>
        comparable
          ? {
              rowSelection: {
                selectedRowKeys: picks,
                hideSelectAll: true,
                onChange: (keys) => setPicks((previous) => nextPicks(previous, keys)),
                getCheckboxProps: (version) => ({
                  'aria-label': T.PICK_LABEL(versionLabel(version)),
                }),
              },
            }
          : {},
      [picks, comparable],
    );

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
        {orderKnown && !comparable ? null : (
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: SPACING.LG }}>
            {orderKnown ? null : <p style={noteStyle}>{T.ORDER_UNKNOWN}</p>}
            {comparable ? (
              <Tooltip title={ready ? undefined : T.COMPARE_PICK_HINT}>
                <Button
                  icon={<SwapOutlined />}
                  disabled={!ready}
                  onClick={() => onCompare(picked)}
                  style={{ marginLeft: 'auto' }}
                >
                  {T.COMPARE_PICKED}
                </Button>
              </Tooltip>
            ) : null}
          </div>
        )}
        <div ref={ref}>
          <DataTable<ImageVersion>
            columns={columns}
            data={versions}
            rowKey={rowKey}
            className="app-table"
            empty={EMPTY}
            containerStyle={TABLE_CONTAINER_STYLE}
            tableProps={tableProps}
          />
        </div>
        {versions.length > 0 ? <p style={noteStyle}>{T.USAGE_LEGEND}</p> : null}
      </div>
    );
  },
);

VersionRows.displayName = 'VersionRows';

export default VersionRows;
