import React, { useMemo, useCallback } from 'react';
import { BUTTON_TEXTS, SLIDE_OUT } from '../../../../../constants';
import { ROLES_CONSTANTS as RC } from '../../constants';
import RoleFormPanel from '../../components/display/shared/RoleFormPanel';
import {
  useRoleActions,
  useRoles,
  useEditRoleSubmit,
  useNameValidation,
  useCanChangeRoleProtection,
} from '../../hooks';
import { convertRoleToFormValues, detectChanges } from '../../utils';
import type { Role, RoleFormValues } from '../../models';
import { Form } from 'antd';

// useWatch first calls its selector with {}, before the form holds the role (no scopes yet).
const roleChanged = (initialValues: RoleFormValues | null, values: RoleFormValues) =>
  Boolean(initialValues && values.scopes && detectChanges(initialValues, values).hasChanges);

interface EditRolePanelProps {
  open: boolean;
  onClose: () => void;
  editingRole: Role | null;
}

const EditRolePanel: React.FC<EditRolePanelProps> = ({ open, onClose, editingRole }) => {
  // The panel mounts per open, so a form of its own starts empty: a shared one merged the last
  // role's values into this one's, since the fields mount a frame after the panel.
  const [form] = Form.useForm<RoleFormValues>();
  const { handleUpdate, submitting } = useRoleActions();
  const { roles } = useRoles();
  const protectionEditable = useCanChangeRoleProtection(editingRole);
  const watchedName = Form.useWatch('name', form) as string | undefined;
  const { isNameInvalid } = useNameValidation({
    roles,
    isEditMode: true,
    currentName: editingRole?.name,
  });

  const initialValues = useMemo(
    () => (editingRole ? convertRoleToFormValues(editingRole) : null),
    [editingRole],
  );

  const selectHasChanges = useCallback(
    (values: RoleFormValues) => roleChanged(initialValues, values),
    [initialValues],
  );
  const hasChanges = Form.useWatch(selectHasChanges, { form, preserve: true });

  const roleForHook =
    editingRole ??
    ({
      id: '',
      name: '',
      description: '',
      version: '',
      type: RC.VALUES.ROLE_TYPE_CUSTOM,
      status: RC.STATUS.ACTIVE,
      categoryRef: '',
      priority: 0,
      scopesAndPermissions: [],
      creationDate: '',
    } as Role);

  const { handleSubmit, isSubmitting } = useEditRoleSubmit({
    id: roleForHook.id,
    role: roleForHook,
    initialValues: initialValues ?? convertRoleToFormValues(null),
    form,
    handleUpdate,
    onSuccess: onClose,
  });

  if (!editingRole || !initialValues) return null;

  return (
    <RoleFormPanel
      open={open}
      onClose={onClose}
      title={SLIDE_OUT.ENTITY_TITLE(RC.LABELS.PANELS.EDIT.TITLE, editingRole.name)}
      primaryLabel={BUTTON_TEXTS.SAVE_CHANGES}
      primaryLoading={submitting || isSubmitting}
      primaryDisabled={!hasChanges || isNameInvalid(watchedName)}
      form={form}
      initialValues={initialValues}
      onSubmit={handleSubmit}
      roles={roles}
      isEditMode
      currentName={editingRole.name}
      protectionReadOnly={!protectionEditable}
    />
  );
};

export default EditRolePanel;
