import { useState, useCallback, useMemo } from 'react';
import {
  buildFilterChips,
  hasAnyAppliedFilter,
  removeFilterChip,
  splitFilterChips,
} from '../../../../utils/layout/filters';

type Filters = Record<string, unknown>;

/** The filter panel's open state and the filters it applied. */
export const useFilterPanelState = () => {
  const [filterPanelOpen, setFilterPanelOpen] = useState(false);
  const [appliedFilters, setAppliedFilters] = useState<Filters>({});

  const openFilterPanel = useCallback(() => setFilterPanelOpen(true), []);
  const closeFilterPanel = useCallback(() => setFilterPanelOpen(false), []);

  const handleFilterChange = useCallback((filters: Filters) => {
    setAppliedFilters(filters);
  }, []);

  const handleFilterApply = useCallback((filters: Filters) => {
    setAppliedFilters(filters);
    setFilterPanelOpen(false);
  }, []);

  const handleFilterReset = useCallback(() => {
    setAppliedFilters({});
  }, []);

  return {
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    appliedFilters,
    setAppliedFilters,
    handleFilterChange,
    handleFilterApply,
    handleFilterReset,
  };
};

/** A filter that stores ids, and the name its chip shows for one (memoized). */
interface NamedFilter {
  key: string;
  name: (id: string) => string;
}

/** A list page's filters and their toolbar chips. `defaults` are the values that filter nothing. */
export const useListFilters = (defaults: Filters, named?: NamedFilter) => {
  const { setAppliedFilters, ...panel } = useFilterPanelState();
  const { appliedFilters } = panel;
  const namedKey = named?.key;
  const nameOf = named?.name;

  const handleRemoveFilterChip = useCallback(
    (key: string, value: string) => {
      setAppliedFilters((current) => removeFilterChip(current, key, value));
    },
    [setAppliedFilters],
  );

  const { visible: filterChips, overflowCount: overflowChipsCount } = useMemo(
    () =>
      splitFilterChips(
        buildFilterChips(appliedFilters, defaults).map((chip) =>
          nameOf && chip.key === namedKey ? { ...chip, label: nameOf(chip.value) } : chip,
        ),
      ),
    [appliedFilters, defaults, namedKey, nameOf],
  );
  const hasActiveFilters = useMemo(
    () => hasAnyAppliedFilter(appliedFilters, defaults),
    [appliedFilters, defaults],
  );

  return {
    ...panel,
    handleRemoveFilterChip,
    filterChips,
    overflowChipsCount,
    hasActiveFilters,
  };
};
