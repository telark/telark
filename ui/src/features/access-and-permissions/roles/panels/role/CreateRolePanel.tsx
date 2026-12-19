import React, { useMemo, useEffect, useCallback } from 'react';
import { useSelector } from 'react-redux';
import type { RootState } from '../../../../../store';
import { ROLES_CONSTANTS as RC } from '../../constants';
import RoleFormPanel from '../../components/display/shared/RoleFormPanel';
import { useRoleActions, useRoleCategories, useNameValidation } from '../../hooks';
import { convertFormValuesToRoleFormData } from '../../utils';
import type { RoleFormValues, ScopeFormValue } from '../../models';
import { Form, type FormInstance } from 'antd';

interface CreateRolePanelProps {
  open: boolean;
  onClose: () => void;
  form: FormInstance<RoleFormValues>;
}

const CreateRolePanel: React.FC<CreateRolePanelProps> = ({ open, onClose, form }) => {
  const { handleCreate, submitting } = useRoleActions();
  // Reads the roles the page already loaded: a refetch here flips an empty list into its loading
  // state, which remounts this panel, which refetches again.
  const roles = useSelector((state: RootState) => state.roles.roles);
  const watchedName = Form.useWatch('name', form) as string | undefined;
  const { isNameInvalid } = useNameValidation({ roles });
  const { defaultCategoryId } = useRoleCategories();

  const initialValues = useMemo<RoleFormValues>(() => {
    const scopes: Record<string, ScopeFormValue> = {};
    RC.SCOPE.DEFAULT_AREAS.forEach((area) => {
      scopes[area.key] = { level: RC.PERMISSION_LEVEL.READ_ONLY };
    });
    return {
      name: '',
      description: '',
      categoryRef: defaultCategoryId,
      type: RC.VALUES.ROLE_TYPE_CUSTOM,
      status: RC.STATUS.ACTIVE,
      scopes,
      validity: { type: RC.VALIDITY_TYPES.PERMANENT },
      protection: {
        preventDeletion: false,
        preventModification: false,
        preventScopeChanges: false,
        lockName: false,
        lockCategory: false,
        softDelete: false,
      },
    };
  }, [defaultCategoryId]);

  useEffect(() => {
    if (open && initialValues) {
      form.setFieldsValue(initialValues);
    }
  }, [open, form, initialValues]);

  const handleFinish = useCallback(
    async (values: RoleFormValues) => {
      const allFormValues = form.getFieldsValue(true) as RoleFormValues;
      const finalValues: RoleFormValues = {
        ...allFormValues,
        scopes: allFormValues.scopes || values.scopes || {},
        protection: allFormValues.protection ||
          values.protection || {
            preventDeletion: false,
            preventModification: false,
            preventScopeChanges: false,
            lockName: false,
            lockCategory: false,
            softDelete: false,
          },
      };
      const roleData = convertFormValuesToRoleFormData(finalValues, 'custom', 'Active');
      // Protection is authorized separately server-side; the untouched default is not a change.
      if (!Object.values(roleData.protection ?? {}).some(Boolean)) delete roleData.protection;
      await handleCreate(roleData);
      form.resetFields();
      onClose();
    },
    [form, handleCreate, onClose],
  );

  return (
    <RoleFormPanel
      open={open}
      onClose={onClose}
      title={RC.LABELS.PANELS.CREATE.TITLE}
      primaryLabel={RC.LABELS.PANELS.CREATE.SUBMIT_BUTTON}
      primaryLoading={submitting}
      primaryDisabled={isNameInvalid(watchedName)}
      form={form}
      initialValues={initialValues}
      onSubmit={handleFinish}
      roles={roles}
    />
  );
};

export default CreateRolePanel;
