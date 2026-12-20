import React, { memo, useMemo } from 'react';
import { Empty, Tag, Tooltip } from 'antd';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  KEYBOARD_TOOLTIP_TRIGGER,
  MONOSPACE_CLASS,
  SPACING,
  TAG_CLASS,
  TOOLTIP_TEXT_BUTTON,
  TRUNCATE_STYLE,
} from '../../../../constants';
import DataTable from '../../../../components/display/table/DataTable';
import { DateAndAge } from '../../../../components/display/details';
import { SCAN_CONFIG, SCAN_TEXTS as T } from '../../constants/scan';
import type { ScanFinding } from '../../models/scan';
import { useElementWidth } from '../../../../hooks/layout';
import { isoFromUnix } from '../../utils/images';
import {
  buildFittedColumns,
  fittingColumns,
  TABLE_CONTAINER_STYLE,
  type ColumnSpec,
} from '../plainColumn';
import { SeverityPill } from './ScanCells';

const C = T.FINDING_COLUMNS;
const W = SCAN_CONFIG.FINDING_WIDTHS;
type ColumnKey = keyof typeof W;
const REQUIRED: ColumnKey[] = ['ID', 'SEVERITY', 'PACKAGE', 'FIXED'];
const OPTIONAL: ColumnKey[] = ['SCORE', 'INSTALLED', 'FOUND'];

const muted: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
};
// Out of the column's content width, so a long title truncates instead of widening the table.
const titleStyle: React.CSSProperties = { ...muted, width: 0, minWidth: '100%' };
const mono = (text: string, color?: string) => (
  <span
    className={MONOSPACE_CLASS}
    title={text}
    style={{ ...TRUNCATE_STYLE, display: 'block', color }}
  >
    {text}
  </span>
);

const IdCell: React.FC<{ finding: ScanFinding; isNew: boolean }> = ({ finding, isNew }) => (
  <span style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XXS, minWidth: 0 }}>
    <span style={{ display: 'flex', alignItems: 'center', gap: SPACING.S6 }}>
      {finding.url ? (
        <a href={finding.url} target="_blank" rel="noopener noreferrer">
          {finding.id}
        </a>
      ) : (
        <span>{finding.id}</span>
      )}
      {isNew ? <Tag className={`${TAG_CLASS.XSMALL} ${TAG_CLASS.AS_IS}`}>{T.NEW_TAG}</Tag> : null}
    </span>
    {finding.title ? (
      <span style={titleStyle} title={finding.title}>
        {finding.title}
      </span>
    ) : null}
  </span>
);

const SeverityCell: React.FC<{ finding: ScanFinding }> = ({ finding }) => {
  const pill = <SeverityPill severity={finding.severity} />;
  if (!finding.severitySource) return pill;
  return (
    <Tooltip title={T.SEVERITY_SOURCE(finding.severitySource)} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
      <button type="button" style={TOOLTIP_TEXT_BUTTON}>
        {pill}
      </button>
    </Tooltip>
  );
};

const FindingsTable: React.FC<{
  items: ScanFinding[];
  pageSize: number;
  empty: string;
  // After it, a finding is one disclosed since the version's first scan.
  firstScannedAt?: number;
}> = memo(({ items, pageSize, empty, firstScannedAt }) => {
  const { ref, width } = useElementWidth<HTMLDivElement>();
  const columns = useMemo(() => {
    const specs: ColumnSpec<ScanFinding, ColumnKey>[] = [
      {
        key: 'ID',
        label: C.ID,
        render: (f) => (
          <IdCell
            finding={f}
            isNew={firstScannedAt !== undefined && f.firstSeenAt > firstScannedAt}
          />
        ),
      },
      { key: 'SEVERITY', label: C.SEVERITY, render: (f) => <SeverityCell finding={f} /> },
      {
        key: 'SCORE',
        label: C.SCORE,
        render: (f) =>
          f.score === undefined ? (
            <span style={muted}>{T.NO_SCORE}</span>
          ) : (
            <span style={{ fontVariantNumeric: 'tabular-nums' }}>
              {f.score.toFixed(SCAN_CONFIG.SCORE_DIGITS)}
            </span>
          ),
      },
      { key: 'PACKAGE', label: C.PACKAGE, render: (f) => mono(f.package) },
      {
        key: 'INSTALLED',
        label: C.INSTALLED,
        render: (f) => mono(f.version, DEFAULT_COLORS.TEXT_SECONDARY),
      },
      {
        key: 'FIXED',
        label: C.FIXED,
        render: (f) =>
          f.fixedVersion ? mono(f.fixedVersion) : <span style={muted}>{T.NO_FIX}</span>,
      },
      {
        key: 'FOUND',
        label: C.FOUND,
        render: (f) => (
          <span style={muted}>
            <DateAndAge date={isoFromUnix(f.firstSeenAt)} />
          </span>
        ),
      },
    ];
    return buildFittedColumns(specs, fittingColumns(width, W, REQUIRED, OPTIONAL), W, 'ID');
  }, [width, firstScannedAt]);
  return (
    <div ref={ref}>
      <DataTable<ScanFinding>
        columns={columns}
        data={items}
        rowKey={(f) => [f.id, f.package, f.version, f.target].join('/')}
        className="app-table"
        empty={<Empty description={empty} />}
        containerStyle={TABLE_CONTAINER_STYLE}
        tableProps={{
          pagination:
            items.length > pageSize ? { pageSize, showSizeChanger: false, size: 'small' } : false,
        }}
      />
    </div>
  );
});

FindingsTable.displayName = 'FindingsTable';

export default FindingsTable;
