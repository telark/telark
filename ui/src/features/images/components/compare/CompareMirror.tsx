import React, { memo } from 'react';
import { Tag } from 'antd';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  LINE_HEIGHT,
  MONOSPACE_CLASS,
  SECTION_LAYOUT,
  SPACING,
  TAG_CLASS,
  TRUNCATE_STYLE,
  getPillColor,
  withAlpha,
} from '../../../../constants';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import type { ImageHealth } from '../../models/images';
import {
  healthAccent,
  healthReasons,
  type MirrorGroup,
  type MirrorRow,
  type RowGroup,
  type Trend,
  type VersionRow,
} from '../../utils/compare';

export interface MirrorHead {
  label: string;
  caption: string;
  health?: ImageHealth;
}

const COLUMNS = `minmax(${CC.MIRROR_SIDE_MIN_PX}px, 1fr) minmax(0, ${CC.MIRROR_MIDDLE_PX}px) minmax(${CC.MIRROR_SIDE_MIN_PX}px, 1fr)`;

const gridStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: COLUMNS,
  columnGap: SPACING.XL,
  alignItems: 'center',
};

const TREND_COLORS: Record<Trend, string> = {
  worse: DEFAULT_COLORS.WARNING_TEXT,
  better: DEFAULT_COLORS.SUCCESS_TEXT,
  same: DEFAULT_COLORS.TEXT_MUTED,
};

// The table elements stay native for assistive technology, laid out by the grid rows below, with
// the user agent's cell padding, bold header and centered header text undone.
const blockStyle: React.CSSProperties = { display: 'block' };

const cellReset: React.CSSProperties = {
  padding: SPACING.NONE,
  fontWeight: 'inherit',
  textAlign: 'inherit',
};

const mutedText: React.CSSProperties = {
  fontSize: FONT_SIZE.SM,
  lineHeight: LINE_HEIGHT.BASE,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const valueStyle: React.CSSProperties = {
  fontSize: FONT_SIZE.LG,
  fontWeight: FONT_WEIGHT.MEDIUM,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
};

const HealthLine: React.FC<{ health?: ImageHealth; align: 'left' | 'right' }> = ({
  health,
  align,
}) => {
  const justify = align === 'right' ? 'flex-end' : 'flex-start';
  if (!health) {
    return <span style={{ ...mutedText, textAlign: align }}>{CT.HEALTH_PENDING}</span>;
  }
  return (
    <span
      style={{ display: 'flex', gap: SPACING.SM, alignItems: 'center', justifyContent: justify }}
    >
      <Tag
        className={TAG_CLASS.AS_IS}
        color={getPillColor(healthAccent(health))}
        style={{ fontVariantNumeric: 'tabular-nums' }}
      >
        {`${CT.HEALTH} ${health.score}`}
      </Tag>
      {health.reasons.length > 0 && (
        <span style={{ ...mutedText, ...TRUNCATE_STYLE }} title={healthReasons(health)}>
          {healthReasons(health)}
        </span>
      )}
    </span>
  );
};

// The before side reads toward the middle (right-aligned), the after side away from it.
const Head: React.FC<{ head: MirrorHead; align: 'left' | 'right' }> = ({ head, align }) => (
  <div
    style={{
      display: 'flex',
      flexDirection: 'column',
      gap: SPACING.XS,
      alignItems: align === 'right' ? 'flex-end' : 'flex-start',
      minWidth: 0,
    }}
  >
    <span
      className={MONOSPACE_CLASS}
      style={{
        ...TRUNCATE_STYLE,
        maxWidth: '100%',
        fontSize: FONT_SIZE.XXL,
        color: DEFAULT_COLORS.TEXT_PRIMARY,
      }}
      title={head.label}
    >
      {head.label}
    </span>
    <span style={mutedText}>{head.caption}</span>
    <HealthLine health={head.health} align={align} />
  </div>
);

const Row: React.FC<{ row: MirrorRow }> = ({ row }) => (
  <tr
    style={{
      ...gridStyle,
      padding: `${SPACING.SM}px ${SPACING.NONE}px`,
      borderTop: SECTION_LAYOUT.SUBTLE_DIVIDER,
      background:
        row.trend === 'worse'
          ? withAlpha(DEFAULT_COLORS.WARNING, CC.WORSE_ROW_ALPHA)
          : 'transparent',
      fontVariantNumeric: 'tabular-nums',
    }}
  >
    <td
      style={{
        ...cellReset,
        textAlign: 'right',
        fontSize: FONT_SIZE.LG,
        color: DEFAULT_COLORS.TEXT_SECONDARY,
      }}
    >
      {row.a}
    </td>
    <th
      scope="row"
      style={{
        ...cellReset,
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        minWidth: 0,
      }}
    >
      <span style={{ ...mutedText, ...TRUNCATE_STYLE, maxWidth: '100%' }} title={row.label}>
        {row.label}
      </span>
      <span
        style={{
          fontSize: FONT_SIZE.MD,
          fontWeight: FONT_WEIGHT.SEMIBOLD,
          color: TREND_COLORS[row.trend],
        }}
      >
        {row.delta}
      </span>
    </th>
    <td style={{ ...cellReset, ...valueStyle }}>{row.b}</td>
  </tr>
);

const groupTitle: React.CSSProperties = {
  margin: `${SPACING.XL}px ${SPACING.NONE}px ${SPACING.XS}px`,
  fontSize: FONT_SIZE.SM,
  fontWeight: FONT_WEIGHT.SEMIBOLD,
  lineHeight: LINE_HEIGHT.BASE,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
  textAlign: 'center',
};

interface GroupTablesProps<R extends { key: string }> {
  groups: RowGroup<R>[];
  align: 'center' | 'left';
  renderRow: (row: R) => React.ReactNode;
}

function GroupTables<R extends { key: string }>({
  groups,
  align,
  renderRow,
}: Readonly<GroupTablesProps<R>>) {
  return groups.map((group) => (
    <section key={group.key} aria-label={group.label}>
      {/* One group alone is named by its tab. */}
      {groups.length > 1 && <h3 style={{ ...groupTitle, textAlign: align }}>{group.label}</h3>}
      <table aria-label={group.label} style={blockStyle}>
        <tbody style={blockStyle}>{group.rows.map(renderRow)}</tbody>
      </table>
    </section>
  ));
}

const renderMirrorRow = (row: MirrorRow) => <Row key={row.key} row={row} />;

// Before on the left, after on the right, each metric and its change in the middle: the Package page mirror.
const CompareMirror: React.FC<{ heads: { a: MirrorHead; b: MirrorHead }; groups: MirrorGroup[] }> =
  memo(({ heads, groups }) => (
    <div style={{ display: 'flex', flexDirection: 'column' }}>
      <div style={{ ...gridStyle, alignItems: 'start', paddingBottom: SPACING.LG }}>
        <Head head={heads.a} align="right" />
        <span />
        <Head head={heads.b} align="left" />
      </div>
      <GroupTables groups={groups} align="center" renderRow={renderMirrorRow} />
    </div>
  ));

// One group of mirror rows without the two heads.
export const MirrorRows: React.FC<{ group: MirrorGroup }> = ({ group }) => (
  <table aria-label={group.label} style={blockStyle}>
    <tbody style={blockStyle}>{group.rows.map(renderMirrorRow)}</tbody>
  </table>
);

CompareMirror.displayName = 'CompareMirror';

const versionRowStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: `minmax(0, ${CC.MIRROR_MIDDLE_PX}px) minmax(${CC.MIRROR_SIDE_MIN_PX}px, 1fr)`,
  columnGap: SPACING.XL,
  alignItems: 'center',
  padding: `${SPACING.SM}px ${SPACING.NONE}px`,
  borderTop: SECTION_LAYOUT.SUBTLE_DIVIDER,
  fontVariantNumeric: 'tabular-nums',
};

const renderVersionRow = (row: VersionRow) => (
  <tr key={row.key} style={versionRowStyle}>
    <th scope="row" style={{ ...cellReset, ...mutedText, ...TRUNCATE_STYLE }} title={row.label}>
      {row.label}
    </th>
    <td style={{ ...cellReset, ...valueStyle }}>{row.value}</td>
  </tr>
);

// One version alone: the mirror's rows as label and value, without a change.
export const VersionMirror: React.FC<{ head: MirrorHead; groups: RowGroup<VersionRow>[] }> = memo(
  ({ head, groups }) => (
    <div style={{ display: 'flex', flexDirection: 'column' }}>
      <div style={{ paddingBottom: SPACING.LG }}>
        <Head head={head} align="left" />
      </div>
      <GroupTables groups={groups} align="left" renderRow={renderVersionRow} />
    </div>
  ),
);

VersionMirror.displayName = 'VersionMirror';

export default CompareMirror;
