import React, { useState, useMemo, useCallback } from 'react';
import { Form } from 'antd';
import { CheckCircleOutlined } from '@ant-design/icons';
import { SearchInput } from '../../../../../components/display/inputs';
import { ToggleButton } from '../../../../../components/display/buttons';
import { useAttachMemberPanel, useDeassignGroupMember } from '../../hooks';
import {
  usePermission,
  ACTION_PERMISSIONS,
} from '../../../../../features/auth/hooks/permissions/permissionEngine';
import MemberList from '../../components/display/member/MemberList';
import GroupAssignedMembersView from '../../components/display/member/GroupAssignedMembersView';
import type { Group } from '../../models';
import { GROUPS_CONSTANTS as GC, ATTACHED_ROLES_CONSTANTS as ARC } from '../../constants';
import { useHasRoleAboveCaller, useRoles } from '../../../roles/hooks';
import { USERS_CONSTANTS as UC } from '../../../users/constants';
import { filterBySearchTerm } from '../../../users/utils/search/filter';
import {
  ASSIGNMENT_PANEL_WIDTH,
  AssignmentPanel,
  formatList,
  useLocalAssignedIds,
} from '../../../shared';

interface AttachMemberPanelProps {
  open: boolean;
  onClose: () => void;
  group: Group | null;
}

const AttachMemberPanel: React.FC<AttachMemberPanelProps> = ({ open, onClose, group }) => {
  const [form] = Form.useForm();
  const currentSelectedUsers = (Form.useWatch('userRefs', form) as string[]) || [];
  const [searchTerm, setSearchTerm] = useState('');
  const [showAssignedOnly, setShowAssignedOnly] = useState(false);
  const [localAssignedIds, setLocalAssignedIds] = useLocalAssignedIds(group, group?.userRefs);

  const {
    currentGroup,
    initialSelectedUsers,
    hasChanges,
    allUsers,
    usersLoading,
    submitting,
    handleSubmit,
  } = useAttachMemberPanel({
    open,
    group,
    form,
    onClose,
    currentSelectedUsers,
  });

  const canAddMember = usePermission(
    ACTION_PERMISSIONS.groups.attachMember.scope,
    ACTION_PERMISSIONS.groups.attachMember.level,
    ACTION_PERMISSIONS.groups.attachMember.deny,
  );
  const canRemoveMember = usePermission(
    ACTION_PERMISSIONS.groups.removeMember.scope,
    ACTION_PERMISSIONS.groups.removeMember.level,
    ACTION_PERMISSIONS.groups.removeMember.deny,
  );

  // Loads the roles the above-caller check reads; members carry the group's roles.
  useRoles();
  const membersBlocked = useHasRoleAboveCaller()(currentGroup?.roleRefs)
    ? ARC.TOOLTIPS.MEMBERS_EXCEED_OWN_ACCESS
    : undefined;

  // Unchecking a member is a removal, checking another user is an add: each has its own rule.
  // Chart-managed (bootstrap) members can't be removed here at all.
  const removeBlockedFor = useCallback(
    (userId: string) => {
      if (allUsers?.find((u) => u.id === userId)?.bootstrap) {
        return UC.LABELS.ACTIONS.BOOTSTRAP_LOCKED_TOOLTIP;
      }
      return canRemoveMember ? membersBlocked : GC.LABELS.ACTIONS.REMOVE_MEMBER_DISABLED_TOOLTIP;
    },
    [allUsers, canRemoveMember, membersBlocked],
  );
  const blockedReason = useCallback(
    (userId: string) => {
      if (initialSelectedUsers.includes(userId)) return removeBlockedFor(userId);
      return canAddMember ? membersBlocked : GC.LABELS.ACTIONS.ADD_MEMBER_DISABLED_TOOLTIP;
    },
    [initialSelectedUsers, removeBlockedFor, canAddMember, membersBlocked],
  );

  const {
    deassignModalOpen,
    deassigningUser,
    isDeassigning,
    openDeassignModal,
    closeDeassignModal,
    handleConfirmDeassign,
  } = useDeassignGroupMember({
    group: currentGroup,
    form,
    onSuccess: setLocalAssignedIds,
  });

  const filteredUsers = useMemo(
    () =>
      filterBySearchTerm(allUsers || [], searchTerm, (u) => [u.username, u.email].filter(Boolean)),
    [allUsers, searchTerm],
  );

  const filteredAssignedUserIds = useMemo(
    () =>
      filterBySearchTerm(localAssignedIds, searchTerm, (id) => {
        const user = allUsers?.find((u) => u.id === id);
        return user ? [user.username, user.email].filter(Boolean) : [];
      }),
    [localAssignedIds, searchTerm, allUsers],
  );

  const handleToggleAssignedOnly = useCallback(() => {
    setShowAssignedOnly((prev) => !prev);
  }, []);

  if (!currentGroup) return null;

  // New members get every role the group carries.
  const grantFor = (values: Record<string, unknown>) => {
    const added = ((values.userRefs as string[] | undefined) ?? []).filter(
      (id) => !initialSelectedUsers.includes(id),
    );
    const names = added.map((id) => allUsers?.find((u) => u.id === id)?.username ?? id);
    return {
      roleIds: added.length > 0 ? (currentGroup.roleRefs ?? []) : [],
      target: formatList(names),
    };
  };

  return (
    <AssignmentPanel
      open={open}
      onClose={onClose}
      title={GC.LABELS.PANELS.ASSIGN_MEMBERS.TITLE}
      entityName={currentGroup.name}
      width={ASSIGNMENT_PANEL_WIDTH.LIST}
      toolbar={
        <>
          <SearchInput
            value={searchTerm}
            onChange={setSearchTerm}
            placeholder={GC.LABELS.PANELS.ASSIGN_MEMBERS.SEARCH_PLACEHOLDER}
            minWidth={300}
          />
          <ToggleButton
            active={showAssignedOnly}
            onClick={handleToggleAssignedOnly}
            label={GC.LABELS.PANELS.ASSIGN_MEMBERS.SHOW_ASSIGNED_BUTTON}
            icon={<CheckCircleOutlined />}
            tooltip={GC.LABELS.PANELS.ASSIGN_MEMBERS.SHOW_ASSIGNED_TOOLTIP}
          />
        </>
      }
      grantFor={grantFor}
      onSubmit={handleSubmit}
      submitButtonText={GC.LABELS.PANELS.ASSIGN_MEMBERS.SUBMIT_BUTTON}
      loading={submitting}
      disabled={!hasChanges || showAssignedOnly}
      form={form}
      initialValues={{ userRefs: initialSelectedUsers }}
      deassign={{
        open: deassignModalOpen,
        onClose: closeDeassignModal,
        onConfirm: handleConfirmDeassign,
        loading: isDeassigning,
        resourceName: deassigningUser?.username,
        title: GC.LABELS.ACTIONS.DEASSIGN_MEMBER_MODAL_TITLE,
        action: GC.LABELS.ACTIONS.DEASSIGN_MEMBER_MODAL_ACTION,
        resourceType: GC.LABELS.ACTIONS.DEASSIGN_MEMBER_RESOURCE_TYPE,
        confirmText: GC.LABELS.ACTIONS.DEASSIGN_MEMBER_MODAL_CONFIRM,
      }}
    >
      {showAssignedOnly ? (
        <GroupAssignedMembersView
          assignedUserIds={filteredAssignedUserIds}
          allUsers={allUsers}
          loading={usersLoading}
          onDeassignClick={openDeassignModal}
          deassignDisabledReason={(user) => removeBlockedFor(user.id)}
        />
      ) : (
        <MemberList
          users={filteredUsers}
          loading={usersLoading}
          allUsers={allUsers}
          blockedReason={blockedReason}
        />
      )}
    </AssignmentPanel>
  );
};

export default AttachMemberPanel;
