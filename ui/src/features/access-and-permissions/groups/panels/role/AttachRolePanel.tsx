import React, { useState, useMemo, useCallback } from 'react';
import { Form } from 'antd';
import { ToggleButton } from '../../../../../components/display/buttons';
import { useAttachRolePanel, useDeassignGroupRole } from '../../hooks';
import {
  usePermission,
  ACTION_PERMISSIONS,
} from '../../../../../features/auth/hooks/permissions/permissionEngine';
import RoleList from '../../components/display/role/RoleList';
import AssignedRolesView from '../../components/display/role/AssignedRolesView';
import RolePanelToolbar from '../../components/display/role/RolePanelToolbar';
import type { Group } from '../../models';
import { useRoleFilterPanel } from '../../hooks/filter/useRoleFilterPanel';
import { GROUPS_CONSTANTS as GC, ATTACHED_ROLES_CONSTANTS as ARC } from '../../constants';
import { useHasRoleAboveCaller } from '../../../roles/hooks';
import { filterBySearchTerm } from '../../../users/utils/search/filter';
import { CheckCircleOutlined } from '@ant-design/icons';
import { ASSIGNMENT_PANEL_WIDTH, AssignmentPanel } from '../../../shared';

type ActiveView = 'select' | 'assigned';

interface AttachRolePanelProps {
  open: boolean;
  onClose: () => void;
  group: Group | null;
}

const AttachRolePanel: React.FC<AttachRolePanelProps> = ({ open, onClose, group }) => {
  const [form] = Form.useForm();
  const watchedRoles = Form.useWatch('roleRefs', form);
  const currentSelectedRoles = useMemo(() => (watchedRoles as string[]) || [], [watchedRoles]);
  const [searchTerm, setSearchTerm] = useState('');
  const [activeView, setActiveView] = useState<ActiveView>('select');

  const {
    currentGroup,
    initialSelectedRoles,
    hasChanges,
    filteredRoles: baseFilteredRoles,
    allRoles,
    rolesLoading,
    submitting,
    handleSubmit,
  } = useAttachRolePanel({
    open,
    group,
    form,
    onClose,
    currentSelectedRoles,
  });

  const canRemoveRole = usePermission(
    ACTION_PERMISSIONS.groups.removeRole.scope,
    ACTION_PERMISSIONS.groups.removeRole.level,
    ACTION_PERMISSIONS.groups.removeRole.deny,
  );
  const canAttachRole = usePermission(
    ACTION_PERMISSIONS.groups.attachRole.scope,
    ACTION_PERMISSIONS.groups.attachRole.level,
    ACTION_PERMISSIONS.groups.attachRole.deny,
  );
  // Without it the role list renders its no-access card instead of the roleRefs field: the toolbar
  // has nothing to act on, and a submit would send an empty selection that removes every role.
  const canViewRoles = usePermission(
    ACTION_PERMISSIONS.roles.view.scope,
    ACTION_PERMISSIONS.roles.view.level,
  );

  // Unchecking an attached role is a removal, checking another is an add: each has its own rule.
  const addBlocked = canAttachRole ? undefined : GC.LABELS.ACTIONS.ATTACH_ROLE_DISABLED_TOOLTIP;
  const removeBlocked = canRemoveRole ? undefined : GC.LABELS.ACTIONS.REMOVE_ROLE_DISABLED_TOOLTIP;
  const blockedReason = useCallback(
    (roleId: string) => (initialSelectedRoles.includes(roleId) ? removeBlocked : addBlocked),
    [initialSelectedRoles, addBlocked, removeBlocked],
  );
  const hasRoleAboveCaller = useHasRoleAboveCaller();

  const {
    deassignModalOpen,
    deassigningRole,
    isDeassigning,
    openDeassignModal,
    closeDeassignModal,
    handleConfirmDeassign,
  } = useDeassignGroupRole({ group: currentGroup, form });

  const {
    filteredRoles,
    filterPanelOpen,
    openFilterPanel,
    closeFilterPanel,
    panelOffsetX,
    filterPanel,
  } = useRoleFilterPanel(baseFilteredRoles, searchTerm);

  const assignedRoleIdsForView = useMemo(() => {
    if (currentSelectedRoles.length > 0) return currentSelectedRoles;
    return currentGroup?.roleRefs ?? [];
  }, [currentSelectedRoles, currentGroup?.roleRefs]);

  const filteredAssignedRoleIds = useMemo(() => {
    return filterBySearchTerm(assignedRoleIdsForView, searchTerm, (id) => {
      const role = allRoles?.find((r) => r.id === id);
      return [role?.name, role?.description];
    });
  }, [assignedRoleIdsForView, searchTerm, allRoles]);

  const handleToggleAssigned = () => {
    setActiveView((prev) => (prev === 'assigned' ? 'select' : 'assigned'));
    closeFilterPanel();
  };

  const isReadOnlyView = activeView === 'assigned';

  if (!currentGroup) return null;

  return (
    <AssignmentPanel
      open={open}
      onClose={onClose}
      title={GC.LABELS.PANELS.ATTACH_ROLES.TITLE}
      entityName={currentGroup.name}
      width={ASSIGNMENT_PANEL_WIDTH.ROLES}
      offsetX={panelOffsetX}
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
              label={GC.LABELS.PANELS.ATTACH_ROLES.SHOW_ASSIGNED_BUTTON}
              icon={<CheckCircleOutlined />}
              tooltip={GC.LABELS.PANELS.ATTACH_ROLES.SHOW_ASSIGNED_TOOLTIP}
            />
          </RolePanelToolbar>
        ) : null
      }
      grantFor={(values) => ({
        roleIds: ((values.roleRefs as string[] | undefined) ?? []).filter(
          (id) => !initialSelectedRoles.includes(id),
        ),
      })}
      onSubmit={handleSubmit}
      submitButtonText={GC.LABELS.PANELS.ATTACH_ROLES.SUBMIT_BUTTON}
      loading={submitting}
      disabled={!hasChanges || isReadOnlyView || !canViewRoles}
      form={form}
      initialValues={{ roleRefs: initialSelectedRoles }}
      overlay={filterPanel}
      deassign={{
        open: deassignModalOpen,
        onClose: closeDeassignModal,
        onConfirm: handleConfirmDeassign,
        loading: isDeassigning,
        resourceName: deassigningRole?.name,
        title: GC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_TITLE,
        action: GC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_ACTION,
        resourceType: GC.LABELS.ACTIONS.DEASSIGN_ROLE_RESOURCE_TYPE,
        confirmText: GC.LABELS.ACTIONS.DEASSIGN_ROLE_MODAL_CONFIRM,
        cancelText: GC.LABELS.MODAL.CANCEL,
      }}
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
    </AssignmentPanel>
  );
};

export default AttachRolePanel;
