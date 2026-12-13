import React, { useState, useMemo, useCallback } from 'react';
import { Form } from 'antd';
import { CheckCircleOutlined, TeamOutlined } from '@ant-design/icons';
import {
  SlideOutPanel,
  ExpandPanelButton,
} from '../../../../../../components/display/panels/slide-out';
import { ToggleButton } from '../../../../../../components/display/buttons';
import { ActionConfirmModal } from '../../../../../../components/display/modal';
import { SLIDE_OUT } from '../../../../../../constants';
import { USERS_CONSTANTS as UC } from '../../../constants';
import { useManageUserRolePanel } from '../../../hooks/panels/role/useManageUserRolePanel';
import { useDeassignUserRole } from '../../../hooks/panels/role/useDeassignUserRole';
import {
  usePermission,
  ACTION_PERMISSIONS,
} from '../../../../../../features/auth/hooks/permissions/permissionEngine';
import { useGroupInheritedRoles } from '../../../hooks/panels/role/useGroupInheritedRoles';
import { useFetchGroups } from '../../../../groups/hooks/data/useFetchGroups';
import { ATTACHED_ROLES_CONSTANTS as ARC } from '../../../../groups/constants';
import { useHasRoleAboveCaller } from '../../../../roles/hooks';
import RoleList from '../../../../groups/components/display/role/RoleList';
import RolePanelToolbar from '../../../../groups/components/display/role/RolePanelToolbar';
import AssignedRolesView from '../../../../groups/components/display/role/AssignedRolesView';
import UserGroupInheritedRolesView from '../../../components/display/manage/role/UserGroupInheritedRolesView';
import { useRoleFilterPanel } from '../../../../groups/hooks/filter/useRoleFilterPanel';
import { CapitalizeFirstLetter } from '../../../../../../utils/helpers/format';
import { filterBySearchTerm } from '../../../utils/search/filter';
import { removalBlockedReason } from '../../../utils/assignment/blocked';
import { AssignmentPanelBody, useGrantConfirm } from '../../../../shared';
import type { User } from '../../../models';

type ActiveView = 'select' | 'assigned' | 'groupRoles';

interface ManageUserRolePanelProps {
  open: boolean;
  onClose: () => void;
  user: User | null;
}

const PANEL_WIDTH = 650;
const PANEL_WIDTH_EXPANDED = 960;

const ManageUserRolePanel: React.FC<ManageUserRolePanelProps> = ({ open, onClose, user }) => {
  const [form] = Form.useForm();
  const currentSelectedRoles = (Form.useWatch('roleRefs', form) as string[]) || [];
  const [searchTerm, setSearchTerm] = useState('');
  const [activeView, setActiveView] = useState<ActiveView>('select');
  const [expanded, setExpanded] = useState(false);
  // Local source of truth for assigned IDs — no timing dependency on roles loading
  const [localAssignedIds, setLocalAssignedIds] = useState<string[]>(() => user?.roleRefs ?? []);

  const [prevUser, setPrevUser] = useState(user);
  if (prevUser !== user) {
    setPrevUser(user);
    setLocalAssignedIds(user?.roleRefs ?? []);
  }

  const { groups, loading: groupsLoading } = useFetchGroups();

  const {
    initialSelectedRoles,
    hasChanges,
    filteredRoles: baseFilteredRoles,
    allRoles,
    rolesLoading,
    submitting,
    handleSubmit,
  } = useManageUserRolePanel({ open, user, form, onClose, currentSelectedRoles });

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
  // Without it the role list renders its no-access card instead of the roleRefs field: the toolbar
  // has nothing to act on, and a submit would send an empty selection that removes every role.
  const canViewRoles = usePermission(
    ACTION_PERMISSIONS.roles.view.scope,
    ACTION_PERMISSIONS.roles.view.level,
  );

  const addBlocked = canAssignRole ? undefined : UC.LABELS.ACTIONS.ASSIGN_ROLE_DISABLED_TOOLTIP;
  const removeBlocked = removalBlockedReason(
    user?.bootstrap,
    canRemoveRole,
    UC.LABELS.ACTIONS.REMOVE_ROLE_DISABLED_TOOLTIP,
  );
  const hasRoleAboveCaller = useHasRoleAboveCaller();
  const panelWidth = expanded ? PANEL_WIDTH_EXPANDED : PANEL_WIDTH;
  const { confirmGrant, modal: grantConfirmModal } = useGrantConfirm(panelWidth);

  const handleDeassignSuccess = useCallback((updatedRoles: string[]) => {
    setLocalAssignedIds(updatedRoles);
  }, []);

  const {
    deassignModalOpen,
    deassigningRole,
    isDeassigning,
    openDeassignModal,
    closeDeassignModal,
    handleConfirmDeassign,
  } = useDeassignUserRole({ user, form, onSuccess: handleDeassignSuccess });

  const groupInheritedRoles = useGroupInheritedRoles(user, allRoles, groups);

  const {
    filteredRoles,
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    panelOffsetX,
    filterPanel,
  } = useRoleFilterPanel(baseFilteredRoles, searchTerm);

  const inheritedGroupsByRoleId = useMemo(
    () =>
      new Map(
        groupInheritedRoles.map(({ role, fromGroups }) => [
          role.id,
          fromGroups.map((g) => CapitalizeFirstLetter(g.name)),
        ]),
      ),
    [groupInheritedRoles],
  );

  const inheritedRoleIds = useMemo(
    () => new Set(inheritedGroupsByRoleId.keys()),
    [inheritedGroupsByRoleId],
  );

  const inheritedRoleReasons = useMemo(
    () =>
      new Map(
        Array.from(inheritedGroupsByRoleId.entries()).map(([roleId, groupNames]) => [
          roleId,
          UC.LABELS.MESSAGES.ROLE_INHERITED_FROM_GROUP(groupNames.join(', ')),
        ]),
      ),
    [inheritedGroupsByRoleId],
  );

  // A role the user already gets through a group can't be picked; otherwise unchecking an
  // assigned role is a removal and checking another is an add, each with its own rule.
  const blockedReason = useCallback(
    (roleId: string) =>
      inheritedRoleReasons.get(roleId) ??
      (initialSelectedRoles.includes(roleId) ? removeBlocked : addBlocked),
    [inheritedRoleReasons, initialSelectedRoles, addBlocked, removeBlocked],
  );

  const filteredAssignedRoleIds = useMemo(() => {
    const allAssignedIds = [...new Set([...localAssignedIds, ...inheritedRoleIds])];
    return filterBySearchTerm(allAssignedIds, searchTerm, (id) => {
      const role = allRoles?.find((r) => r.id === id);
      return [role?.name, role?.description];
    });
  }, [localAssignedIds, inheritedRoleIds, searchTerm, allRoles]);

  const filteredGroupInheritedRoles = useMemo(
    () =>
      filterBySearchTerm(groupInheritedRoles, searchTerm, ({ role }) => [
        role.name,
        role.description,
      ]),
    [groupInheritedRoles, searchTerm],
  );

  const handleToggleAssigned = () => {
    setActiveView((prev) => (prev === 'assigned' ? 'select' : 'assigned'));
    closeFilterPanel();
  };

  const handleToggleGroupRoles = () => {
    setActiveView((prev) => (prev === 'groupRoles' ? 'select' : 'groupRoles'));
    closeFilterPanel();
  };

  const isReadOnlyView = activeView !== 'select';

  if (!user) return null;

  return (
    <>
      <SlideOutPanel
        open={open}
        onClose={onClose}
        title={SLIDE_OUT.ENTITY_TITLE(
          UC.LABELS.PANELS.MANAGE_ROLE.TITLE,
          CapitalizeFirstLetter(user.fullname || user.username),
        )}
        width={panelWidth}
        offsetX={panelOffsetX}
        headerExtra={
          <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((prev) => !prev)} />
        }
        formContent={
          <AssignmentPanelBody
            toolbar={
              canViewRoles ? (
                <RolePanelToolbar
                  searchTerm={searchTerm}
                  onSearchChange={setSearchTerm}
                  onFilterClick={openFilterPanel}
                  filterDisabled={filterPanelOpen || isReadOnlyView}
                >
                  <ToggleButton
                    active={activeView === 'assigned'}
                    onClick={handleToggleAssigned}
                    label={UC.LABELS.PANELS.MANAGE_ROLE.SHOW_ASSIGNED_BUTTON}
                    icon={<CheckCircleOutlined />}
                    tooltip={UC.LABELS.PANELS.MANAGE_ROLE.SHOW_ASSIGNED_TOOLTIP}
                  />
                  <ToggleButton
                    active={activeView === 'groupRoles'}
                    onClick={handleToggleGroupRoles}
                    label={UC.LABELS.PANELS.MANAGE_ROLE.FROM_GROUPS_BUTTON}
                    icon={<TeamOutlined />}
                    tooltip={UC.LABELS.PANELS.MANAGE_ROLE.FROM_GROUPS_TOOLTIP}
                  />
                </RolePanelToolbar>
              ) : null
            }
          >
            {activeView === 'assigned' && (
              <AssignedRolesView
                assignedRoleIds={filteredAssignedRoleIds}
                allRoles={allRoles}
                loading={rolesLoading}
                onDeassignClick={openDeassignModal}
                deassignDisabledReason={(role) =>
                  removeBlocked ??
                  (hasRoleAboveCaller([role.id]) ? ARC.TOOLTIPS.EXCEEDS_OWN_ACCESS : undefined)
                }
                inheritedRoleIds={inheritedRoleIds}
                inheritedGroupsByRoleId={inheritedGroupsByRoleId}
              />
            )}
            {activeView === 'groupRoles' && (
              <UserGroupInheritedRolesView
                items={filteredGroupInheritedRoles}
                loading={rolesLoading || groupsLoading}
              />
            )}
            {activeView === 'select' && (
              <RoleList
                roles={filteredRoles}
                loading={rolesLoading}
                allRoles={allRoles}
                blockedReason={blockedReason}
              />
            )}
          </AssignmentPanelBody>
        }
        onSubmit={(values) =>
          confirmGrant(
            ((values.roleRefs as string[] | undefined) ?? []).filter(
              (id) => !initialSelectedRoles.includes(id),
            ),
            CapitalizeFirstLetter(user.fullname || user.username),
            () => handleSubmit(values),
          )
        }
        onCancel={onClose}
        submitButtonText={UC.LABELS.PANELS.MANAGE_ROLE.SUBMIT_BUTTON}
        loading={submitting}
        disabled={!hasChanges || isReadOnlyView || !canViewRoles}
        form={form}
        initialValues={{ roleRefs: initialSelectedRoles }}
      />
      {filterPanel}
      <ActionConfirmModal
        open={deassignModalOpen}
        onClose={closeDeassignModal}
        onConfirm={handleConfirmDeassign}
        title={UC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_TITLE}
        action={UC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_ACTION}
        resourceName={CapitalizeFirstLetter(deassigningRole?.name ?? '')}
        resourceType={UC.LABELS.ACTIONS.DEASSIGN_ROLE_RESOURCE_TYPE}
        confirmText={UC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_CONFIRM}
        loading={isDeassigning}
        getContainer={() => document.body}
        offsetRight={panelWidth}
      />
      {grantConfirmModal}
    </>
  );
};

export default ManageUserRolePanel;
