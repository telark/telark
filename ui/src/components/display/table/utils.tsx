import React from 'react';
import type { TableColumnType } from 'antd';
import SortHeader from './Sort';
import { TABLE_DEFAULTS } from './constants';
import type { GenerateColumnCtx } from '../../../interfaces/layout/table';

export const generateColumn = <V = unknown, T = unknown>(
  cfg: {
    key: string;
    label: string;
    align?: 'left' | 'center';
    icon?: React.ReactNode;
    width?: number;
    render?: (value: V, record: T) => React.ReactNode;
    headerBg?: string;
    activeColor?: string;
    inactiveColor?: string;
    sortable?: boolean;
  },
  ctx: GenerateColumnCtx,
) => {
  const {
    key,
    label,
    align = TABLE_DEFAULTS.HEADER_ALIGN_DEFAULT,
    icon,
    width,
    render,
    headerBg,
    activeColor,
    inactiveColor,
    sortable = true,
  } = cfg;
  const { activeSortKey, sortOrder, onSort } = ctx;
  const HEADER_BG = headerBg ?? TABLE_DEFAULTS.HEADER_BG;
  const isActive = key ? activeSortKey === key : false;
  const handleSort = key ? () => onSort(key) : undefined;
  return {
    title: (
      <SortHeader
        label={label}
        align={align}
        leftIcon={icon}
        sortable={sortable}
        isActive={isActive}
        onSort={handleSort}
        activeColor={activeColor}
        inactiveColor={inactiveColor}
      />
    ),
    key,
    dataIndex: key,
    align,
    onHeaderCell: () => ({
      style: { background: HEADER_BG },
      ...(sortable &&
        handleSort && {
          'aria-sort': isActive ? TABLE_DEFAULTS.ARIA_SORT[sortOrder] : ('none' as const),
        }),
    }),
    ...(render ? { render } : {}),
    ...(width ? { width } : {}),
  };
};

// Pinned to the right edge: when the columns outgrow the page, the others scroll sideways
// under it and the row actions stay in view.
export const generateActionsColumn = <T,>(
  key: string,
  width: number,
  render: (record: T) => React.ReactNode,
) => ({
  title: '',
  key,
  align: 'right' as const,
  width,
  fixed: 'right' as const,
  onHeaderCell: () => ({ style: { background: TABLE_DEFAULTS.HEADER_BG } }),
  render: (_: unknown, record: T) => render(record),
});

const widthOf = (column: { width?: string | number }): number =>
  typeof column.width === 'number' ? column.width : 0;

/** The `droppable` keys (least important first) to leave out until the widths fit `available`. */
export const overflowingColumnKeys = <T,>(
  columns: TableColumnType<T>[],
  droppable: readonly string[],
  available: number,
  reserved: number,
): string[] => {
  let used = reserved + columns.reduce((sum, column) => sum + widthOf(column), 0);
  const dropped: string[] = [];
  for (const key of droppable) {
    if (available <= 0 || used <= available) break;
    const column = columns.find((c) => c.key === key);
    if (!column) continue;
    used -= widthOf(column);
    dropped.push(key);
  }
  return dropped;
};
