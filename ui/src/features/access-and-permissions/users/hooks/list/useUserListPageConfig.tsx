import React, { useMemo } from 'react';
import { useSelector } from 'react-redux';
import { Empty } from 'antd';
import type { PageLayoutConfig } from '../../../../../interfaces/layout/page';
import type { FilterChip } from '../../../../../interfaces/layout/toolbar';
import type { SortOrder } from '../../../../../utils/layout/sort';
import { USERS_CONSTANTS as UC } from '../../constants';
import { DEFAULT_COLORS, Icons } from '../../../../../constants';
import type { RootState } from '../../../../../store';
import { useFetchGroups } from '../../../groups/hooks';
import { useRoles } from '../../../roles/hooks';
import { useUserLockReason } from '../user/useUserLockReason';
import Columns from '../../components/display/list/Columns';
import { generateActionsColumn } from '../../../../../components/display/table/utils';
import { UserActionsColumn } from '../../components/display/list/UserActionsColumn';
import { useUserListConfig } from '../../config/userListConfig';
import { usePermission, ACTION_PERMISSIONS } from '../../../../auth/hooks';
import type { User } from '../../models';

// Least important first: they leave while the columns overflow the page.
const DROPPABLE_COLUMNS = [
  UC.KEYS.CREATION_DATE,
  UC.KEYS.EMAIL,
  UC.KEYS.FULLNAME,
  UC.KEYS.ROLES,
  UC.KEYS.INVITE,
];

const UserIcon = Icons.User;

// Table props stay stable (PageLayout re-renders the table only when one changes), so opening a
// panel, which re-renders this page, leaves the table alone.
const rowKey = (record: User) => record.id;
const USERS_EMPTY = (
  <Empty
    description={UC.LABELS.EMPTY.NO_USERS_FOUND}
    // Off scale, kept exact: marginTop 22 (XL to XXL).
    image={<UserIcon size={64} style={{ color: DEFAULT_COLORS.ICON_MUTED, marginTop: 22 }} />}
  />
);

interface UseUserListPageConfigOptions {
  sortKey: string | null;
  sortOrder: SortOrder;
  handleSort: (key: string) => void;
  selectedUsers: React.Key[];
  setSelectedUsers: (keys: React.Key[]) => void;
  currentPage: number;
  setCurrentPage: (page: number) => void;
  pageSize: number;
  setPageSize: (size: number) => void;
  sortedUsers: User[];
  paginatedUsers: User[];
  loadFailed: boolean;
  hasSelection: boolean;
  handleViewUser: (user: User) => void;
  handleEditUser: (user: User) => void;
  onCreateUserClick: () => void;
  canCreateUser?: boolean;
  onFilterClick?: () => void;
  onBulkDeleteClick?: () => void;
  onManageRoleClick?: () => void;
  onManageGroupClick?: () => void;
  searchValue: string;
  onSearchChange: (value: string) => void;
  onSearchSubmit?: () => void;
  bulkMode: boolean;
  onToggleBulkMode: () => void;
  filterChips: FilterChip[];
  overflowChipsCount: number;
  onRemoveFilterChip: (key: string, value: string) => void;
  hasActiveFilters: boolean;
  onClearAllFilters: () => void;
}

export const useUserListPageConfig = ({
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
  loadFailed,
  handleViewUser,
  handleEditUser,
  onCreateUserClick,
  canCreateUser,
  onFilterClick,
  onBulkDeleteClick,
  onManageRoleClick,
  onManageGroupClick,
  searchValue,
  onSearchChange,
  onSearchSubmit,
  bulkMode,
  onToggleBulkMode,
  filterChips,
  overflowChipsCount,
  onRemoveFilterChip,
  hasActiveFilters,
  onClearAllFilters,
}: UseUserListPageConfigOptions): PageLayoutConfig<User> => {
  const canAssignRole = usePermission(
    ACTION_PERMISSIONS.users.manageRoles.scope,
    ACTION_PERMISSIONS.users.manageRoles.level,
    ACTION_PERMISSIONS.users.manageRoles.deny,
  );
  const canRemoveRole = usePermission(
    ACTION_PERMISSIONS.users.removeRole.scope,
    ACTION_PERMISSIONS.users.removeRole.level,
    ACTION_PERMISSIONS.users.removeRole.deny,
  );
  const canAddToGroup = usePermission(
    ACTION_PERMISSIONS.users.manageGroups.scope,
    ACTION_PERMISSIONS.users.manageGroups.level,
    ACTION_PERMISSIONS.users.manageGroups.deny,
  );
  const canRemoveFromGroup = usePermission(
    ACTION_PERMISSIONS.users.removeFromGroup.scope,
    ACTION_PERMISSIONS.users.removeFromGroup.level,
    ACTION_PERMISSIONS.users.removeFromGroup.deny,
  );
  // The panels gate each row on its add or remove rule, so either one opens them.
  const canManageRole = canAssignRole || canRemoveRole;
  const canManageGroup = canAddToGroup || canRemoveFromGroup;
  const canBulkDeleteUser = usePermission(
    ACTION_PERMISSIONS.users.delete.scope,
    ACTION_PERMISSIONS.users.delete.level,
    ACTION_PERMISSIONS.users.delete.deny,
  );
  const canViewGroups = usePermission(
    ACTION_PERMISSIONS.groups.view.scope,
    ACTION_PERMISSIONS.groups.view.level,
  );
  useRoles();
  const lockReasonFor = useUserLockReason();
  const bulkDeleteLockReason = useMemo(
    () =>
      sortedUsers
        .filter((user) => selectedUsers.includes(user.id))
        .map(lockReasonFor)
        .find(Boolean),
    [sortedUsers, selectedUsers, lockReasonFor],
  );

  const { listToolbar } = useUserListConfig({
    searchValue,
    onSearchChange,
    onSearchSubmit,
    onCreateUserClick,
    canCreateUser,
    selectedUsersCount: selectedUsers.length,
    onFilterClick,
    onBulkDeleteClick,
    onManageRoleClick,
    onManageGroupClick,
    canManageRole,
    canManageGroup,
    canBulkDeleteUser,
    bulkDeleteLockReason,
    // A failed load shows no count rather than "0 members" beside the error.
    totalCount: loadFailed ? undefined : sortedUsers.length,
    pageCount: paginatedUsers.length,
    bulkMode,
    onToggleBulkMode,
    filterChips,
    overflowChipsCount,
    onRemoveFilterChip,
    hasActiveFilters,
    onClearAllFilters,
  });

  useFetchGroups();
  const groups = useSelector((state: RootState) => state.groups.groups);

  const ctx = useMemo(
    () => ({ activeSortKey: sortKey ?? UC.KEYS.CREATION_DATE, sortOrder, onSort: handleSort }),
    [sortKey, sortOrder, handleSort],
  );

  const userColumns = useMemo(
    () => Columns(ctx, groups, canViewGroups),
    [ctx, groups, canViewGroups],
  );

  const columns = useMemo(
    () => [
      ...userColumns,
      generateActionsColumn<User>(UC.KEYS.ACTIONS, UC.SIZES.COLUMNS.ACTIONS, (record) => (
        <UserActionsColumn record={record} onEdit={handleEditUser} />
      )),
    ],
    [userColumns, handleEditUser],
  );

  const rowSelection = useMemo(
    () =>
      bulkMode
        ? {
            selectedRowKeys: selectedUsers,
            onChange: (keys: React.Key[]) => setSelectedUsers(keys),
          }
        : undefined,
    [bulkMode, selectedUsers, setSelectedUsers],
  );

  return useMemo(
    () => ({
      title: UC.LABELS.HEADER_TITLE,
      subtitle: UC.LABELS.HEADER_SUBTITLE,
      breadcrumbs: [],
      listToolbar,
      columns,
      droppableColumns: DROPPABLE_COLUMNS,
      data: paginatedUsers,
      rowKey,
      pagination: {
        currentPage,
        pageSize,
        total: sortedUsers.length,
        onPageChange: (page: number) => setCurrentPage(page),
        onPageSizeChange: (size: number) => {
          setPageSize(size);
          setCurrentPage(1);
        },
        pageSizeOptions: [10, 20, 50, 100],
        showRowsLabel: UC.LABELS.PAGINATION.SHOW_ROWS,
      },
      rowSelection,
      onRowClick: handleViewUser,
      empty: USERS_EMPTY,
    }),
    [
      listToolbar,
      columns,
      paginatedUsers,
      currentPage,
      pageSize,
      sortedUsers.length,
      rowSelection,
      handleViewUser,
      setCurrentPage,
      setPageSize,
    ],
  );
};
