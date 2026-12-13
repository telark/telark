import { useCallback } from 'react';
import { getCategoryName } from '../../../categories/utils/helpers';
import type { Category } from '../../../categories/models';
import { ROLES_CONSTANTS as RC } from '../../constants';
import { useListFilters } from '../../../shared';

// Every single-choice role filter starts on "all", which filters nothing.
const FILTER_DEFAULTS = {
  [RC.KEYS.FILTER_ROLE_TYPE]: RC.KEYS.FILTER_ALL,
  [RC.KEYS.CATEGORY]: RC.KEYS.FILTER_ALL,
  [RC.KEYS.VALIDITY]: RC.KEYS.FILTER_ALL,
  [RC.KEYS.STATUS]: RC.KEYS.FILTER_ALL,
};

export const useRoleFilters = (categories: Category[]) => {
  // The category filter stores ids; the chip shows the category name.
  const categoryName = useCallback((id: string) => getCategoryName(id, categories), [categories]);
  return useListFilters(FILTER_DEFAULTS, { key: RC.KEYS.CATEGORY, name: categoryName });
};
