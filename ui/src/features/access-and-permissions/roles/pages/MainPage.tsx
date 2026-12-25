import React, { useState, useMemo, useCallback } from 'react';
import {
  useRoles,
  useRolePanelState,
  useRoleListState,
  useRoleListPageConfig,
  useRoleFilters,
} from '../hooks';
import { usePermission, ACTION_PERMISSIONS } from '../../../auth/hooks';
import { useCategories } from '../../categories/hooks';
import { CATEGORIES_CONSTANTS } from '../../categories/constants';
import { deduplicateCategoriesByName } from '../../categories/utils/helpers';
import { applyRoleFilters } from '../../groups/utils';
import { SLIDE_OUT } from '../../../../constants';
import { noop } from '../../../../utils/helpers/noop';
import { EntityListPage } from '../../shared/components/list-page/EntityListPage';
import { buildAttachRoleFilterFields } from '../../groups/config/attachRoleFilterConfig';
import { useRoleCategoryOptions } from '../../groups/hooks/categories/useRoleCategoryOptions';
import { CreateRolePanel, EditRolePanel, ViewRolePanel } from '../panels';
import { AddCategoryPanel } from '../../categories/panels';
import type { AppDispatch } from '../../../../store';
import { useBulkDelete } from '../../shared/hooks/useBulkDelete';
import { deleteRoleThunk } from '../store';
import { ROLES_CONSTANTS as RPC } from '../constants';
import type { Role, RoleFormValues } from '../models';
import type { FormInstance } from 'antd';
import RolesEmptyPage from './RolesEmptyPage';

const deleteRole = (dispatch: AppDispatch, id: string) => dispatch(deleteRoleThunk(id)).unwrap();

const MainPage: React.FC = () => {
  const { roles, loaded, error, refetch } = useRoles();
  const canCreateRole = usePermission(
    ACTION_PERMISSIONS.roles.create.scope,
    ACTION_PERMISSIONS.roles.create.level,
    ACTION_PERMISSIONS.roles.create.deny,
  );
  const canEditRole = usePermission(
    ACTION_PERMISSIONS.roles.edit.scope,
    ACTION_PERMISSIONS.roles.edit.level,
    ACTION_PERMISSIONS.roles.edit.deny,
  );
  const [searchTerm, setSearchTerm] = useState('');
  const [addCategoryPanelOpen, setAddCategoryPanelOpen] = useState(false);

  const { categories } = useCategories(CATEGORIES_CONSTANTS.SCOPES.ROLES);
  const uniqueCategories = useMemo(
    () => deduplicateCategoriesByName(categories ?? []),
    [categories],
  );

  const {
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    appliedFilters,
    handleFilterChange,
    handleFilterApply,
    handleFilterReset,
    handleRemoveFilterChip,
    filterChips,
    overflowChipsCount,
    hasActiveFilters,
  } = useRoleFilters(uniqueCategories);

  const {
    createPanelOpen,
    editPanelOpen,
    viewPanelOpen,
    viewingRole,
    editingRole,
    createForm,
    openCreatePanel,
    closeCreatePanel,
    openEditPanel,
    closeEditPanel,
    openViewPanel,
    closeViewPanel,
  } = useRolePanelState();

  const customRoles = useMemo(() => roles.filter((r) => r.type !== RPC.TYPE.BUILT_IN), [roles]);

  const filteredRoles = useMemo(
    () => applyRoleFilters(customRoles, appliedFilters, searchTerm),
    [customRoles, appliedFilters, searchTerm],
  );

  const {
    sortKey,
    sortOrder,
    selected: selectedRoles,
    setSelected: setSelectedRoles,
    currentPage,
    pageSize,
    setCurrentPage,
    setPageSize,
    handleSort,
    sorted: sortedRoles,
    paginated: paginatedRoles,
    bulkMode,
    toggleBulkMode,
  } = useRoleListState(filteredRoles);

  const [bulkDeleteModalOpen, setBulkDeleteModalOpen] = useState(false);
  const { isDeleting, handleBulkDelete } = useBulkDelete({
    selected: selectedRoles,
    setSelected: setSelectedRoles,
    deleteOne: deleteRole,
    texts: RPC.LABELS.ACTIONS,
  });
  const handleConfirmBulkDelete = useCallback(async () => {
    await handleBulkDelete();
    setBulkDeleteModalOpen(false);
  }, [handleBulkDelete]);

  const handleViewRole = useCallback((role: Role) => openViewPanel(role), [openViewPanel]);
  const handleEditRole = useCallback((role: Role) => openEditPanel(role), [openEditPanel]);

  const handleViewPanelEdit = useCallback(() => {
    if (viewingRole) {
      closeViewPanel();
      setTimeout(() => openEditPanel(viewingRole), SLIDE_OUT.HANDOFF_DELAY_MS);
    }
  }, [viewingRole, closeViewPanel, openEditPanel]);

  const pageConfig = useRoleListPageConfig({
    sortKey,
    handleSort,
    sortOrder: sortOrder ?? 'desc',
    selectedRoles,
    setSelectedRoles,
    bulkMode,
    onToggleBulkMode: toggleBulkMode,
    onBulkDeleteClick: () => setBulkDeleteModalOpen(true),
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    sortedRoles,
    paginatedRoles,
    handleViewRole,
    handleEditRole: canEditRole ? handleEditRole : noop,
    onCreateRoleClick: openCreatePanel,
    canCreateRole,
    onFilterClick: openFilterPanel,
    onAddCategoryClick: () => setAddCategoryPanelOpen(true),
    searchValue: searchTerm,
    onSearchChange: setSearchTerm,
    filterChips,
    overflowChipsCount,
    onRemoveFilterChip: handleRemoveFilterChip,
    hasActiveFilters,
    onClearAllFilters: handleFilterReset,
  });

  const shouldShowEmpty = useMemo(
    () => Array.isArray(roles) && customRoles.length === 0 && !error && loaded,
    [roles, customRoles.length, error, loaded],
  );

  const augmentedPageConfig = {
    ...pageConfig,
    loaded,
    fullPageLoading: !loaded,
    error,
    onRetry: refetch,
  };

  const createPanelNode = createPanelOpen ? (
    <CreateRolePanel
      open={createPanelOpen}
      onClose={closeCreatePanel}
      form={createForm as FormInstance<RoleFormValues>}
    />
  ) : null;

  const { categoryOptions: roleCategoryOptions } = useRoleCategoryOptions();
  const filterFields = useMemo(
    () => buildAttachRoleFilterFields(roleCategoryOptions),
    [roleCategoryOptions],
  );

  if (shouldShowEmpty) {
    return (
      <>
        <RolesEmptyPage onCreateRoleClick={openCreatePanel} canCreate={canCreateRole} />
        {createPanelNode}
      </>
    );
  }

  return (
    <EntityListPage
      pageConfig={augmentedPageConfig}
      filter={{
        open: filterPanelOpen,
        onClose: closeFilterPanel,
        fields: filterFields,
        value: appliedFilters,
        onFilterChange: handleFilterChange,
        onApply: handleFilterApply,
        onReset: handleFilterReset,
      }}
      bulkDelete={{
        open: bulkDeleteModalOpen,
        onClose: () => setBulkDeleteModalOpen(false),
        onConfirm: handleConfirmBulkDelete,
        title: RPC.LABELS.ACTIONS.BULK_DELETE_MODAL_TITLE,
        resourceName: RPC.LABELS.ACTIONS.BULK_DELETE_RESOURCE(selectedRoles.length),
        note: RPC.LABELS.ACTIONS.BULK_DELETE_NOTE,
        confirmText: RPC.LABELS.DELETE_MODAL_OK,
        cancelText: RPC.LABELS.ACTIONS.CANCEL,
        loading: isDeleting,
      }}
      afterFilter={
        addCategoryPanelOpen && (
          <AddCategoryPanel
            open={addCategoryPanelOpen}
            onClose={() => setAddCategoryPanelOpen(false)}
            scope={CATEGORIES_CONSTANTS.SCOPES.ROLES}
          />
        )
      }
    >
      {createPanelOpen && (
        <CreateRolePanel open={createPanelOpen} onClose={closeCreatePanel} form={createForm} />
      )}
      {editPanelOpen && editingRole && (
        <EditRolePanel open={editPanelOpen} onClose={closeEditPanel} editingRole={editingRole} />
      )}
      {viewPanelOpen && viewingRole && (
        <ViewRolePanel
          open={viewPanelOpen}
          onClose={closeViewPanel}
          role={viewingRole}
          onEdit={canEditRole ? handleViewPanelEdit : undefined}
        />
      )}
    </EntityListPage>
  );
};

export default MainPage;
