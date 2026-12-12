import type React from 'react';
import type { TableColumnType, ThemeConfig } from 'antd';
import { SPACING, TRUNCATED_CELL_STYLE } from '../../../constants';
import { generateColumn } from '../../../components/display/table/utils';
import { noop } from '../../../utils/helpers/noop';

const NO_SORT = { activeSortKey: '', sortOrder: 'asc' as const, onSort: noop };

// A left-aligned column without sorting: the detail tables keep the server's order.
export const plainColumn = <T,>(
  key: string,
  label: string,
  render: (row: T) => React.ReactNode,
  width?: number,
): TableColumnType<T> =>
  generateColumn<unknown, T>(
    { key, label, align: 'left', width, sortable: false, render: (_, row) => render(row) },
    NO_SORT,
  );

// A cell's text, ellipsized in its column, the whole of it on hover.
export const truncatedCell = (text: string, color?: string) => (
  <span style={{ ...TRUNCATED_CELL_STYLE, color }} title={text}>
    {text}
  </span>
);

// A table inside a section card shows the card's surface, as the other sections do, not the page
// color antd's theme gives every table and its header.
export const TABLE_ON_CARD_THEME: ThemeConfig = {
  components: { Table: { colorBgContainer: 'transparent', headerBg: 'transparent' } },
};

// The list table's frame, flush with the page, as PageLayout draws it.
export const TABLE_CONTAINER_STYLE: React.CSSProperties = {
  background: 'transparent',
  // Off scale, kept exact: borderRadius 0 (square corners, RADIUS has no zero).
  borderRadius: 0,
  padding: SPACING.NONE,
};

// The required columns, then the optional ones (most important first) while their widths fit.
export const fittingColumns = <K extends string>(
  available: number,
  widths: Record<K, number>,
  required: K[],
  optional: K[],
): Set<K> => {
  const fitting = new Set<K>(required);
  let used = required.reduce((sum, key) => sum + widths[key], 0);
  for (const key of optional) {
    used += widths[key];
    if (available > 0 && used > available) break;
    fitting.add(key);
  }
  return fitting;
};

export interface ColumnSpec<T, K extends string> {
  key: K;
  label: string;
  render: (row: T) => React.ReactNode;
}

// The visible columns at their widths, but `flexible`, which takes what the others leave.
export const buildFittedColumns = <T, K extends string>(
  specs: ColumnSpec<T, K>[],
  visible: Set<K>,
  widths: Record<K, number>,
  flexible: K,
): TableColumnType<T>[] =>
  specs
    .filter((spec) => visible.has(spec.key))
    .map(({ key, label, render }) =>
      plainColumn<T>(key, label, render, key === flexible ? undefined : widths[key]),
    );
