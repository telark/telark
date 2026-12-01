import React, { useState, useMemo, useCallback } from 'react';
import { Form } from 'antd';
import { CheckCircleOutlined } from '@ant-design/icons';
import {
  SlideOutPanel,
  ExpandPanelButton,
} from '../../../../../../components/display/panels/slide-out';
import { SearchInput } from '../../../../../../components/display/inputs';
import { ToggleButton } from '../../../../../../components/display/buttons';
import { ActionConfirmModal } from '../../../../../../components/display/modal';
import { SLIDE_OUT } from '../../../../../../constants';
import { USERS_CONSTANTS as UC } from '../../../constants';
import { useManageUserGroupPanel } from '../../../hooks/panels/group/useManageUserGroupPanel';
import { useDeassignUserGroup } from '../../../hooks/panels/group/useDeassignUserGroup';
import {
  usePermission,
  ACTION_PERMISSIONS,
} from '../../../../../../features/auth/hooks/permissions/permissionEngine';
import UserGroupSelectList from '../../../components/display/manage/group/UserGroupSelectList';
import UserAssignedGroupsView from '../../../components/display/manage/group/UserAssignedGroupsView';
import { CapitalizeFirstLetter } from '../../../../../../utils/helpers/format';
import { filterBySearchTerm } from '../../../utils/search/filter';
import { removalBlockedReason } from '../../../utils/assignment/blocked';
import { ATTACHED_ROLES_CONSTANTS as ARC } from '../../../../groups/constants';
import { useHasRoleAboveCaller } from '../../../../roles/hooks';
import { AssignmentPanelBody, useGrantConfirm } from '../../../../shared';
import type { User } from '../../../models';

interface ManageUserGroupPanelProps {
  open: boolean;
  onClose: () => void;
  user: User | null;
}

const PANEL_WIDTH = 600;
const PANEL_WIDTH_EXPANDED = 900;

const ManageUserGroupPanel: React.FC<ManageUserGroupPanelProps> = ({ open, onClose, user }) => {
  const [form] = Form.useForm();
  const currentSelectedGroups = (Form.useWatch('groupRefs', form) as string[]) || [];
  const [searchTerm, setSearchTerm] = useState('');
  const [showAssignedOnly, setShowAssignedOnly] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [localAssignedIds, setLocalAssignedIds] = useState<string[]>(() => user?.groupRefs ?? []);

  const [prevUser, setPrevUser] = useState(user);
  if (prevUser !== user) {
    setPrevUser(user);
    setLocalAssignedIds(user?.groupRefs ?? []);
  }

  const { initialSelectedGroups, hasChanges, groups, groupsLoading, submitting, handleSubmit } =
    useManageUserGroupPanel({ open, user, form, onClose, currentSelectedGroups });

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

  // Unchecking a current group is a removal, checking another is an add: each has its own rule.
  const addBlocked = canAddToGroup ? undefined : UC.LABELS.ACTIONS.ADD_TO_GROUP_DISABLED_TOOLTIP;
  const removeBlocked = removalBlockedReason(
    user?.bootstrap,
    canRemoveFromGroup,
    UC.LABELS.ACTIONS.REMOVE_FROM_GROUP_DISABLED_TOOLTIP,
  );
  const hasRoleAboveCaller = useHasRoleAboveCaller();
  // Joining or leaving a group that carries a role above the caller changes that role's holders.
  const aboveCallerBlocked = useCallback(
    (groupId: string) =>
      hasRoleAboveCaller(groups?.find((g) => g.id === groupId)?.roleRefs)
        ? ARC.TOOLTIPS.GROUP_EXCEEDS_OWN_ACCESS
        : undefined,
    [groups, hasRoleAboveCaller],
  );
  const blockedReason = useCallback(
    (groupId: string) =>
      (initialSelectedGroups.includes(groupId) ? removeBlocked : addBlocked) ??
      aboveCallerBlocked(groupId),
    [initialSelectedGroups, addBlocked, removeBlocked, aboveCallerBlocked],
  );

  const handleDeassignSuccess = useCallback((updatedGroups: string[]) => {
    setLocalAssignedIds(updatedGroups);
  }, []);

  const {
    deassignModalOpen,
    deassigningGroup,
    isDeassigning,
    openDeassignModal,
    closeDeassignModal,
    handleConfirmDeassign,
  } = useDeassignUserGroup({ user, form, onSuccess: handleDeassignSuccess });

  const filteredGroups = useMemo(
    () => filterBySearchTerm(groups || [], searchTerm, (g) => [g.name, g.description]),
    [groups, searchTerm],
  );

  const filteredAssignedGroupIds = useMemo(
    () =>
      filterBySearchTerm(localAssignedIds, searchTerm, (id) => {
        const group = groups?.find((g) => g.id === id);
        return [group?.name, group?.description];
      }),
    [localAssignedIds, searchTerm, groups],
  );

  const handleToggleAssignedOnly = () => {
    setShowAssignedOnly((prev) => !prev);
  };

  const panelWidth = expanded ? PANEL_WIDTH_EXPANDED : PANEL_WIDTH;
  const { confirmGrant, modal: grantConfirmModal } = useGrantConfirm(panelWidth);

  if (!user) return null;

  // Joining a group grants every role it carries.
  const submitGroups = (values: Record<string, unknown>) => {
    const added = new Set(
      (values.groupRefs as string[]).filter((id) => !initialSelectedGroups.includes(id)),
    );
    const roleIds = groups.filter((g) => added.has(g.id)).flatMap((g) => g.roleRefs ?? []);
    return confirmGrant(roleIds, CapitalizeFirstLetter(user.fullname || user.username), () =>
      handleSubmit(values),
    );
  };

  return (
    <>
      <SlideOutPanel
        open={open}
        onClose={onClose}
        title={SLIDE_OUT.ENTITY_TITLE(
          UC.LABELS.PANELS.MANAGE_GROUP.TITLE,
          CapitalizeFirstLetter(user.fullname || user.username),
        )}
        width={panelWidth}
        headerExtra={
          <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((prev) => !prev)} />
        }
        formContent={
          <AssignmentPanelBody
            toolbar={
              <>
                <SearchInput
                  value={searchTerm}
                  onChange={setSearchTerm}
                  placeholder={UC.LABELS.PANELS.MANAGE_GROUP.SEARCH_PLACEHOLDER}
                  minWidth={300}
                />
                <ToggleButton
                  active={showAssignedOnly}
                  onClick={handleToggleAssignedOnly}
                  label={UC.LABELS.PANELS.MANAGE_GROUP.SHOW_ASSIGNED_BUTTON}
                  icon={<CheckCircleOutlined />}
                  tooltip={UC.LABELS.PANELS.MANAGE_GROUP.SHOW_ASSIGNED_TOOLTIP}
                />
              </>
            }
          >
            {showAssignedOnly ? (
              <UserAssignedGroupsView
                assignedGroupIds={filteredAssignedGroupIds}
                allGroups={groups}
                loading={groupsLoading}
                onDeassignClick={openDeassignModal}
                deassignDisabledReason={(group) => removeBlocked ?? aboveCallerBlocked(group.id)}
              />
            ) : (
              <UserGroupSelectList
                groups={filteredGroups}
                loading={groupsLoading}
                allGroups={groups}
                blockedReason={blockedReason}
              />
            )}
          </AssignmentPanelBody>
        }
        onSubmit={submitGroups}
        onCancel={onClose}
        submitButtonText={UC.LABELS.PANELS.MANAGE_GROUP.SUBMIT_BUTTON}
        loading={submitting}
        disabled={!hasChanges || showAssignedOnly}
        form={form}
        initialValues={{ groupRefs: initialSelectedGroups }}
      />
      <ActionConfirmModal
        open={deassignModalOpen}
        onClose={closeDeassignModal}
        onConfirm={handleConfirmDeassign}
        title={UC.LABELS.ACTIONS.DEASSIGN_GROUP_MODAL_TITLE}
        action={UC.LABELS.ACTIONS.DEASSIGN_GROUP_MODAL_ACTION}
        resourceName={CapitalizeFirstLetter(deassigningGroup?.name ?? '')}
        resourceType={UC.LABELS.ACTIONS.DEASSIGN_GROUP_RESOURCE_TYPE}
        confirmText={UC.LABELS.ACTIONS.DEASSIGN_GROUP_MODAL_CONFIRM}
        loading={isDeassigning}
        getContainer={() => document.body}
        offsetRight={panelWidth}
      />
      {grantConfirmModal}
    </>
  );
};

export default ManageUserGroupPanel;
