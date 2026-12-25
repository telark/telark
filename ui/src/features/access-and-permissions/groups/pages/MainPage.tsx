import React, { useState, useMemo, useCallback } from 'react';
import {
  useFetchGroups,
  useGroupListState,
  useGroupListInteractions,
  useGroupPanelState,
  useGroupListPageConfig,
  useGroupFilters,
} from '../hooks';
import { usePermission, ACTION_PERMISSIONS } from '../../../auth/hooks';
import { useCategories } from '../../categories/hooks';
import { CATEGORIES_CONSTANTS } from '../../categories/constants';
import { applyGroupFilters, mapCategoriesToFilterOptions } from '../utils';
import { SLIDE_OUT } from '../../../../constants';
import { noop } from '../../../../utils/helpers/noop';
import { EntityListPage } from '../../shared/components/list-page/EntityListPage';
import { buildGroupFilterFields } from '../config/groupFilterConfig';
import {
  CreateGroupPanel,
  EditGroupPanel,
  ViewGroupPanel,
  AttachRolePanel,
  AttachMemberPanel,
} from '../panels';
import { AddCategoryPanel } from '../../categories/panels';
import type { AppDispatch } from '../../../../store';
import type { Group } from '../models';
import { useBulkDelete } from '../../shared/hooks/useBulkDelete';
import { GROUPS_CONSTANTS } from '../constants';
import { deleteGroupThunk } from '../store';
import GroupsEmptyPage from './GroupsEmptyPage';

const deleteGroup = (dispatch: AppDispatch, id: string) => dispatch(deleteGroupThunk(id)).unwrap();

const MainPage: React.FC = () => {
  const canCreateGroup = usePermission(
    ACTION_PERMISSIONS.groups.create.scope,
    ACTION_PERMISSIONS.groups.create.level,
    ACTION_PERMISSIONS.groups.create.deny,
  );
  const canEditGroup = usePermission(
    ACTION_PERMISSIONS.groups.edit.scope,
    ACTION_PERMISSIONS.groups.edit.level,
    ACTION_PERMISSIONS.groups.edit.deny,
  );
  const canDeleteGroup = usePermission(
    ACTION_PERMISSIONS.groups.delete.scope,
    ACTION_PERMISSIONS.groups.delete.level,
    ACTION_PERMISSIONS.groups.delete.deny,
  );
  const [addCategoryPanelOpen, setAddCategoryPanelOpen] = useState(false);
  const { groups, loaded, error, refetch } = useFetchGroups();
  const { categories, loaded: categoriesLoaded } = useCategories(
    CATEGORIES_CONSTANTS.SCOPES.GROUPS,
  );
  const [searchTerm, setSearchTerm] = useState('');
  const categoryOptions = useMemo(
    () => mapCategoriesToFilterOptions(categories || []),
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
  } = useGroupFilters(categoryOptions);

  const filteredGroups = useMemo(
    () => applyGroupFilters(groups, appliedFilters, searchTerm),
    [groups, appliedFilters, searchTerm],
  );

  const {
    sortKey,
    sortOrder,
    selected: selectedGroups,
    currentPage,
    pageSize,
    setCurrentPage,
    setPageSize,
    setSelected: setSelectedGroups,
    handleSort,
    sorted: sortedGroups,
    paginated: paginatedGroups,
    selectedCount,
    bulkMode,
    toggleBulkMode,
  } = useGroupListState(filteredGroups);

  const {
    createPanelOpen,
    editPanelOpen,
    viewPanelOpen,
    attachRolePanelOpen,
    attachMemberPanelOpen,
    viewingGroup,
    editingGroup,
    attachingRoleGroup,
    attachingMemberGroup,
    createForm,
    editForm,
    openCreatePanel,
    closeCreatePanel,
    openEditPanel,
    closeEditPanel,
    openViewPanel,
    closeViewPanel,
    openAttachRolePanel,
    closeAttachRolePanel,
    openAttachMemberPanel,
    closeAttachMemberPanel,
  } = useGroupPanelState();

  const { handleViewGroup } = useGroupListInteractions({
    selectedGroups,
    groups: filteredGroups,
    onEdit: openEditPanel,
    onView: openViewPanel,
  });

  const [bulkDeleteModalOpen, setBulkDeleteModalOpen] = useState(false);
  const { isDeleting, handleBulkDelete } = useBulkDelete({
    selected: selectedGroups,
    setSelected: setSelectedGroups,
    deleteOne: deleteGroup,
    texts: GROUPS_CONSTANTS.LABELS.ACTIONS,
  });

  const handleBulkDeleteClick = useCallback(() => {
    if (selectedCount >= 2) {
      setBulkDeleteModalOpen(true);
    }
  }, [selectedCount]);

  const handleConfirmBulkDelete = useCallback(async () => {
    await handleBulkDelete();
    setBulkDeleteModalOpen(false);
  }, [handleBulkDelete]);

  const handleAttachRoleClick = useCallback(() => {
    if (selectedCount === 1 && filteredGroups) {
      const selectedId = selectedGroups[0] as string;
      const selectedGroup = filteredGroups.find((g) => g.id === selectedId);
      if (selectedGroup) {
        openAttachRolePanel(selectedGroup);
      }
    }
  }, [selectedCount, filteredGroups, selectedGroups, openAttachRolePanel]);

  const handleAttachMemberClick = useCallback(() => {
    if (selectedCount === 1 && filteredGroups) {
      const selectedId = selectedGroups[0] as string;
      const selectedGroup = filteredGroups.find((g) => g.id === selectedId);
      if (selectedGroup) {
        openAttachMemberPanel(selectedGroup);
      }
    }
  }, [selectedCount, filteredGroups, selectedGroups, openAttachMemberPanel]);

  const handleCloseBulkDeleteModal = useCallback(() => {
    setBulkDeleteModalOpen(false);
  }, []);

  const handleViewPanelEdit = useCallback(
    (group: Group) => {
      closeViewPanel();
      setTimeout(() => openEditPanel(group), SLIDE_OUT.HANDOFF_DELAY_MS);
    },
    [closeViewPanel, openEditPanel],
  );

  const onAddCategoryClick = useCallback(() => setAddCategoryPanelOpen(true), []);
  const closeAddCategoryPanel = useCallback(() => setAddCategoryPanelOpen(false), []);

  const shouldShowEmpty = useMemo(
    () => Array.isArray(groups) && groups.length === 0 && !error && loaded,
    [groups, error, loaded],
  );

  const pageConfig = useGroupListPageConfig({
    sortKey,
    sortOrder,
    handleSort,
    selectedGroups,
    setSelectedGroups,
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    sortedGroups,
    paginatedGroups,
    handleViewGroup,
    handleEditClick: canEditGroup ? openEditPanel : noop,
    onCreateGroupClick: openCreatePanel,
    canCreateGroup,
    onAddCategoryClick,
    selectedGroupsCount: selectedCount,
    onBulkDeleteClick: handleBulkDeleteClick,
    onAttachRoleClick: handleAttachRoleClick,
    onAttachMemberClick: handleAttachMemberClick,
    onFilterClick: openFilterPanel,
    searchValue: searchTerm,
    onSearchChange: setSearchTerm,
    onSearchSubmit: undefined,
    bulkMode,
    onToggleBulkMode: toggleBulkMode,
    filterChips,
    overflowChipsCount,
    onRemoveFilterChip: handleRemoveFilterChip,
    hasActiveFilters,
    onClearAllFilters: handleFilterReset,
  });

  const filterFields = useMemo(() => buildGroupFilterFields(categoryOptions), [categoryOptions]);

  if (shouldShowEmpty) {
    return (
      <GroupsEmptyPage
        createPanelOpen={createPanelOpen}
        onCloseCreatePanel={closeCreatePanel}
        onCreateGroupClick={openCreatePanel}
        canCreate={canCreateGroup}
        createForm={createForm}
      />
    );
  }

  const augmentedPageConfig = {
    ...pageConfig,
    loaded: loaded && categoriesLoaded,
    fullPageLoading: !loaded || !categoriesLoaded,
    error,
    onRetry: refetch,
  };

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
        onClose: handleCloseBulkDeleteModal,
        onConfirm: handleConfirmBulkDelete,
        title: GROUPS_CONSTANTS.LABELS.ACTIONS.BULK_DELETE_MODAL_TITLE,
        resourceName: GROUPS_CONSTANTS.LABELS.ACTIONS.BULK_DELETE_RESOURCE(selectedCount),
        confirmText: GROUPS_CONSTANTS.LABELS.ACTIONS.DELETE_MODAL_OK,
        cancelText: GROUPS_CONSTANTS.LABELS.MODAL.CANCEL,
        loading: isDeleting,
      }}
    >
      {createPanelOpen && (
        <CreateGroupPanel open={createPanelOpen} onClose={closeCreatePanel} form={createForm} />
      )}
      {editPanelOpen && editingGroup && (
        <EditGroupPanel
          open={editPanelOpen}
          onClose={closeEditPanel}
          editingGroup={editingGroup}
          form={editForm}
        />
      )}
      {addCategoryPanelOpen && (
        <AddCategoryPanel
          open={addCategoryPanelOpen}
          onClose={closeAddCategoryPanel}
          scope={CATEGORIES_CONSTANTS.SCOPES.GROUPS}
        />
      )}
      {viewPanelOpen && viewingGroup && (
        <ViewGroupPanel
          open={viewPanelOpen}
          onClose={closeViewPanel}
          group={viewingGroup}
          onEdit={canEditGroup ? () => handleViewPanelEdit(viewingGroup) : undefined}
          canDelete={canDeleteGroup}
        />
      )}
      {attachRolePanelOpen && attachingRoleGroup && (
        <AttachRolePanel
          open={attachRolePanelOpen}
          onClose={closeAttachRolePanel}
          group={attachingRoleGroup}
        />
      )}
      {attachMemberPanelOpen && attachingMemberGroup && (
        <AttachMemberPanel
          open={attachMemberPanelOpen}
          onClose={closeAttachMemberPanel}
          group={attachingMemberGroup}
        />
      )}
    </EntityListPage>
  );
};

export default MainPage;
