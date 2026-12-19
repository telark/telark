import React, { useState, useMemo, useCallback } from 'react';
import { getCurrentUser } from '../../../auth/utils';
import { usePermission, ACTION_PERMISSIONS } from '../../../auth/hooks';
import { useUsers, useUserFilters, useUserListState } from '../hooks';
import { useUserListPageConfig } from '../hooks/list/useUserListPageConfig';
import { useUserPanelState } from '../hooks/panels/user/useUserPanelState';
import { applyUserFilters } from '../utils/filter/applyUserFilters';
import { SLIDE_OUT } from '../../../../constants';
import { noop } from '../../../../utils/helpers/noop';
import { EntityListPage } from '../../shared/components/list-page/EntityListPage';
import { buildUserFilterFields } from '../config/userFilterConfig';
import {
  CreateUserPanel,
  ManageUserStatePanel,
  ViewUserPanel,
  ManageUserRolePanel,
  ManageUserGroupPanel,
} from '../panels';
import type { AppDispatch } from '../../../../store';
import { useBulkDelete } from '../../shared/hooks/useBulkDelete';
import { USERS_CONSTANTS } from '../constants';
import { deleteUserThunk } from '../store';
import type { User } from '../models';
import UsersEmptyPage from './UsersEmptyPage';

const filterFields = buildUserFilterFields();

const deleteUser = (dispatch: AppDispatch, id: string) => dispatch(deleteUserThunk(id)).unwrap();

const MainPage: React.FC = () => {
  const { users, loaded, error, refetch } = useUsers();
  const canCreateUser = usePermission(
    ACTION_PERMISSIONS.users.create.scope,
    ACTION_PERMISSIONS.users.create.level,
    ACTION_PERMISSIONS.users.create.deny,
  );
  const canSuspendUser = usePermission(
    ACTION_PERMISSIONS.users.suspend.scope,
    ACTION_PERMISSIONS.users.suspend.level,
    ACTION_PERMISSIONS.users.suspend.deny,
  );
  const canDeleteUser = usePermission(
    ACTION_PERMISSIONS.users.delete.scope,
    ACTION_PERMISSIONS.users.delete.level,
    ACTION_PERMISSIONS.users.delete.deny,
  );
  const [searchTerm, setSearchTerm] = useState('');
  const [bulkDeleteModalOpen, setBulkDeleteModalOpen] = useState(false);

  const {
    filterPanelOpen,
    closeFilterPanel,
    appliedFilters,
    handleFilterChange,
    handleFilterApply,
    handleFilterReset,
    handleRemoveFilterChip,
    filterChips,
    overflowChipsCount,
    hasActiveFilters,
    openFilterPanel,
  } = useUserFilters();

  const {
    createPanelOpen,
    editPanelOpen,
    viewPanelOpen,
    manageRolePanelOpen,
    manageGroupPanelOpen,
    viewingUser,
    editingUser,
    managingRoleUser,
    managingGroupUser,
    createForm,
    editForm,
    openCreatePanel,
    closeCreatePanel,
    openEditPanel,
    closeEditPanel,
    openViewPanel,
    closeViewPanel,
    openManageRolePanel,
    closeManageRolePanel,
    openManageGroupPanel,
    closeManageGroupPanel,
  } = useUserPanelState();

  // The bootstrap account is never listed here. Pickers and actor names still show it.
  const usersExcludingSelf = useMemo(() => {
    const currentUserId = getCurrentUser()?.id;
    return users.filter((u) => !u.bootstrap && u.id !== currentUserId);
  }, [users]);

  const filteredUsers = useMemo(
    () => applyUserFilters(usersExcludingSelf, appliedFilters, searchTerm),
    [usersExcludingSelf, appliedFilters, searchTerm],
  );

  const {
    sortKey,
    sortOrder,
    selected: selectedUsers,
    currentPage,
    pageSize,
    setCurrentPage,
    setPageSize,
    setSelected: setSelectedUsers,
    handleSort,
    sorted: sortedUsers,
    paginated: paginatedUsers,
    bulkMode,
    toggleBulkMode,
  } = useUserListState(filteredUsers);

  const { isDeleting, handleBulkDelete } = useBulkDelete({
    selected: selectedUsers,
    setSelected: setSelectedUsers,
    deleteOne: deleteUser,
    texts: USERS_CONSTANTS.LABELS.ACTIONS,
  });

  const handleViewUser = useCallback((user: User) => openViewPanel(user), [openViewPanel]);
  const handleEditUser = useCallback((user: User) => openEditPanel(user), [openEditPanel]);

  const handleViewPanelEdit = useCallback(() => {
    if (viewingUser) {
      closeViewPanel();
      setTimeout(() => openEditPanel(viewingUser), SLIDE_OUT.HANDOFF_DELAY_MS);
    }
  }, [viewingUser, closeViewPanel, openEditPanel]);

  const handleManageRolesClick = useCallback(() => {
    if (selectedUsers.length === 1) {
      const selectedId = selectedUsers[0] as string;
      const selectedUser = filteredUsers.find((u) => u.id === selectedId);
      if (selectedUser) openManageRolePanel(selectedUser);
    }
  }, [selectedUsers, filteredUsers, openManageRolePanel]);

  const handleManageGroupsClick = useCallback(() => {
    if (selectedUsers.length === 1) {
      const selectedId = selectedUsers[0] as string;
      const selectedUser = filteredUsers.find((u) => u.id === selectedId);
      if (selectedUser) openManageGroupPanel(selectedUser);
    }
  }, [selectedUsers, filteredUsers, openManageGroupPanel]);

  const handleBulkDeleteClick = useCallback(() => {
    if (selectedUsers.length >= 2) setBulkDeleteModalOpen(true);
  }, [selectedUsers.length]);

  const handleConfirmBulkDelete = useCallback(async () => {
    await handleBulkDelete();
    setBulkDeleteModalOpen(false);
  }, [handleBulkDelete]);

  const handleCloseBulkDeleteModal = useCallback(() => {
    setBulkDeleteModalOpen(false);
  }, []);

  const pageConfig = useUserListPageConfig({
    sortKey,
    sortOrder,
    handleSort,
    selectedUsers,
    setSelectedUsers,
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    sortedUsers,
    paginatedUsers,
    loadFailed: Boolean(error),
    hasSelection: selectedUsers.length > 0,
    handleViewUser,
    handleEditUser: canSuspendUser ? handleEditUser : noop,
    onCreateUserClick: openCreatePanel,
    canCreateUser,
    onFilterClick: openFilterPanel,
    onBulkDeleteClick: handleBulkDeleteClick,
    onManageRoleClick: handleManageRolesClick,
    onManageGroupClick: handleManageGroupsClick,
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

  const shouldShowEmpty = useMemo(
    () => Array.isArray(users) && usersExcludingSelf.length === 0 && !error && loaded,
    [users, usersExcludingSelf.length, error, loaded],
  );

  if (shouldShowEmpty) {
    return (
      <>
        <UsersEmptyPage onCreateUserClick={openCreatePanel} canCreate={canCreateUser} />
        {createPanelOpen && (
          <CreateUserPanel open={createPanelOpen} onClose={closeCreatePanel} form={createForm} />
        )}
      </>
    );
  }

  const augmentedPageConfig = {
    ...pageConfig,
    loaded,
    fullPageLoading: !loaded,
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
        title: USERS_CONSTANTS.LABELS.ACTIONS.BULK_DELETE_MODAL_TITLE,
        resourceName: USERS_CONSTANTS.LABELS.ACTIONS.BULK_DELETE_RESOURCE(selectedUsers.length),
        confirmText: USERS_CONSTANTS.LABELS.ACTIONS.DELETE_MODAL_OK,
        cancelText: USERS_CONSTANTS.LABELS.MODAL.CANCEL,
        loading: isDeleting,
      }}
    >
      {createPanelOpen && (
        <CreateUserPanel open={createPanelOpen} onClose={closeCreatePanel} form={createForm} />
      )}
      {editPanelOpen && editingUser && (
        <ManageUserStatePanel
          open={editPanelOpen}
          onClose={closeEditPanel}
          editingUser={editingUser}
          form={editForm}
        />
      )}
      {viewPanelOpen && viewingUser && (
        <ViewUserPanel
          open={viewPanelOpen}
          onClose={closeViewPanel}
          user={viewingUser}
          onEdit={canSuspendUser ? handleViewPanelEdit : undefined}
          canDelete={canDeleteUser}
        />
      )}
      {manageRolePanelOpen && managingRoleUser && (
        <ManageUserRolePanel
          open={manageRolePanelOpen}
          onClose={closeManageRolePanel}
          user={managingRoleUser}
        />
      )}
      {manageGroupPanelOpen && managingGroupUser && (
        <ManageUserGroupPanel
          open={manageGroupPanelOpen}
          onClose={closeManageGroupPanel}
          user={managingGroupUser}
        />
      )}
    </EntityListPage>
  );
};

export default MainPage;
