import React from 'react';
import type { TableColumnType } from 'antd';
import type { ListToolbarProps } from './toolbar';
import type { TablePaginationConfig } from './table';

export interface PageLayoutConfig<T = unknown> {
  title: string;
  subtitle?: string;
  breadcrumbs?: Array<{ label: string; to?: string; onClick?: () => void }>;
  /** Page-level tabs rendered between the header and the toolbar. */
  tabs?: React.ReactNode;
  listToolbar: ListToolbarProps;
  columns: TableColumnType<T>[];
  /** Column keys, least important first, that leave while the columns' widths overflow the
   *  measured box: the table never runs wider than the page. */
  droppableColumns?: readonly string[];
  data: T[];
  rowKey: string | ((record: T) => string);
  pagination: TablePaginationConfig;
  rowSelection?: {
    selectedRowKeys: React.Key[];
    onChange: (keys: React.Key[]) => void;
    /** Hides or disables the checkbox of rows that are not selectable (e.g. group headers). */
    getCheckboxProps?: (record: T) => { disabled?: boolean; style?: React.CSSProperties };
  };
  onRowClick?: (record: T) => void;
  empty?: React.ReactNode;
  /** Renders in place of the table once the list is ready (a card grid), under the same toolbar,
   *  states and pagination. */
  content?: React.ReactNode;
  loading?: boolean;
  /** The list arrived once (the slice's `loaded`). Until then the page shows its loader, never
   *  rows kept from an earlier visit or an empty table. Unset counts as loaded. */
  loaded?: boolean;
  /** Loads behind the full-page loader instead of this frame: set while the list is unknown
   *  on a page whose empty state is a page of its own. */
  fullPageLoading?: boolean;
  error?: string | null;
  onRetry?: () => void;
}
