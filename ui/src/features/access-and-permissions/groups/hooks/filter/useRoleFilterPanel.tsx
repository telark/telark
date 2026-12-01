import React, { useMemo } from 'react';
import { FilterPanel } from '../../../../../components/display/panels/filter';
import { buildAttachRoleFilterFields } from '../../config/attachRoleFilterConfig';
import { applyRoleFilters } from '../../utils';
import { useRoleCategoryOptions } from '../categories/useRoleCategoryOptions';
import { useFilterPanelState } from '../../../shared';
import type { Role } from '../../../roles/models';

const FILTER_PANEL_WIDTH = 480;

/** A role picker panel's filter panel, and the roles that pass it and the search. */
export const useRoleFilterPanel = (roles: Role[] | undefined, searchTerm: string) => {
  const {
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    appliedFilters,
    handleFilterChange,
    handleFilterApply,
    handleFilterReset,
  } = useFilterPanelState();
  const { categoryOptions } = useRoleCategoryOptions();

  const filterFields = useMemo(
    () => buildAttachRoleFilterFields(categoryOptions),
    [categoryOptions],
  );

  const filteredRoles = useMemo(
    () => applyRoleFilters(roles, appliedFilters, searchTerm),
    [roles, appliedFilters, searchTerm],
  );

  const filterPanel = (
    <FilterPanel
      open={filterPanelOpen}
      onClose={closeFilterPanel}
      width={FILTER_PANEL_WIDTH}
      fields={filterFields}
      onFilterChange={handleFilterChange}
      onApply={handleFilterApply}
      onReset={handleFilterReset}
    />
  );

  return {
    filteredRoles,
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    /** How far the panel moves aside while the filter panel is open. */
    panelOffsetX: filterPanelOpen ? FILTER_PANEL_WIDTH : 0,
    filterPanel,
  };
};
