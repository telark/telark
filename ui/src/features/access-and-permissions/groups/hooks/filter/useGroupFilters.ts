import { useCallback } from 'react';
import type { FilterOption } from '../../../../../interfaces/layout/filters';
import { GROUPS_CONSTANTS as GC } from '../../constants';
import { useListFilters } from '../../../shared';

// The category filter starts on "all", which filters nothing.
const FILTER_DEFAULTS = { [GC.KEYS.FILTER_CATEGORY]: GC.KEYS.FILTER_CATEGORY_ALL };

export const useGroupFilters = (categoryOptions: FilterOption[]) => {
  // The category filter stores ids; the chip shows the category name.
  const categoryName = useCallback(
    (id: string) => categoryOptions.find((opt) => opt.value === id)?.label ?? id,
    [categoryOptions],
  );
  return useListFilters(FILTER_DEFAULTS, { key: GC.KEYS.FILTER_CATEGORY, name: categoryName });
};
