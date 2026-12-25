import type React from 'react';
import { useState, useMemo, useCallback } from 'react';
import { useSortState, sortData } from '../../../../utils/layout/sort';
import type { SortFieldConfig } from '../../../../utils/layout/sort';

/** Sort, selection, paging and bulk mode for the groups, roles and users lists. */
export const useEntityListState = <T>(items: T[], sortFields: SortFieldConfig<T>[]) => {
  const { sortKey, sortOrder, handleSort } = useSortState({
    defaultSortKey: 'creationDate',
    defaultSortOrder: 'desc',
  });
  const [selected, setSelected] = useState<React.Key[]>([]);
  const [currentPage, setCurrentPage] = useState<number>(1);
  const [pageSize, setPageSize] = useState<number>(10);

  const sorted = useMemo(
    () => sortData(items, sortKey, sortOrder, sortFields),
    [items, sortKey, sortOrder, sortFields],
  );

  const paginated = useMemo(() => {
    const start = (currentPage - 1) * pageSize;
    return sorted.slice(start, start + pageSize);
  }, [sorted, currentPage, pageSize]);

  const [bulkMode, setBulkMode] = useState(false);
  // Leaving bulk mode hides the selection column, so a selection kept behind it
  // would act on rows the user can no longer see.
  const toggleBulkMode = useCallback(() => {
    if (bulkMode) setSelected([]);
    setBulkMode(!bulkMode);
  }, [bulkMode]);

  return {
    sortKey,
    sortOrder,
    handleSort,
    selected,
    setSelected,
    selectedCount: selected.length,
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    sorted,
    paginated,
    bulkMode,
    toggleBulkMode,
  };
};
