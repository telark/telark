import { useMemo, useEffect, useRef } from 'react';
import { useSelector } from 'react-redux';
import type { FormInstance } from 'antd';
import { RootState } from '../../../../../../store';
import {
  useGroupNameValidator,
  useGroupFormState,
  useGroupFormSelectOptions,
  useGroupMutations,
} from '../../';
import { normalizeGroupFormData } from '../../../utils';
import type { Group, GroupFormData } from '../../../models';
import { textChanged } from '../../../../../shared';

interface UseGroupFormPanelOptions {
  open: boolean;
  /** The group to edit; none creates a new one. */
  editingGroup?: Group | null;
  form: FormInstance<GroupFormData>;
  onClose: () => void;
}

// Membership is edited in Manage Members only; resending it here would revert concurrent changes.
const changedFields = (group: Group, values: Record<string, unknown>) => {
  const { name, categoryRef } = values as Partial<GroupFormData>;
  const description = (values.description as string | undefined)?.trim();
  return {
    name: textChanged(group.name, name) ? name : undefined,
    description: textChanged(group.description, description) ? description : undefined,
    categoryRef: textChanged(group.categoryRef, categoryRef) ? categoryRef : undefined,
  };
};

export const useGroupFormPanel = ({
  open,
  editingGroup,
  form,
  onClose,
}: UseGroupFormPanelOptions) => {
  const isEditMode = Boolean(editingGroup);
  const groups = useSelector((state: RootState) => state.groups.groups);
  const { handleCreate, handleUpdate, submitting } = useGroupMutations();
  const { categoryOptions, defaultCategoryId } = useGroupFormSelectOptions();
  const previousGroupIdRef = useRef<string | null>(null);
  const previousOpenRef = useRef(false);

  const editValues = useMemo<GroupFormData | null>(
    () =>
      editingGroup
        ? {
            name: editingGroup.name,
            description: editingGroup.description,
            categoryRef: editingGroup.categoryRef,
            userRefs: editingGroup.userRefs,
          }
        : null,
    [editingGroup],
  );

  const { nameValidator, normalizeName } = useGroupNameValidator({
    groups,
    isEditMode,
    currentName: editingGroup?.name,
  });

  const { handleValuesChange, handleFieldsChange, hasFormErrors, hasChanges } = useGroupFormState({
    form,
    isEditMode,
    initialValues: editValues,
  });

  useEffect(() => {
    const isOpening = open && !previousOpenRef.current;
    const groupChanged = editingGroup?.id !== previousGroupIdRef.current;

    if (open && editValues && (isOpening || groupChanged)) {
      form.setFieldsValue(editValues);
    }

    previousOpenRef.current = open;
    previousGroupIdRef.current = editingGroup?.id || null;
  }, [open, editingGroup?.id, editValues, form]);

  const handleSubmit = async (values: Record<string, unknown>) => {
    if (editingGroup) {
      await handleUpdate(editingGroup.id, changedFields(editingGroup, values));
    } else {
      await handleCreate(normalizeGroupFormData(values));
    }
    form.resetFields();
    onClose();
  };

  return {
    isEditMode,
    initialValues: editValues ?? { name: '', description: '', categoryRef: defaultCategoryId },
    nameValidator,
    normalizeName,
    categoryOptions,
    handleValuesChange,
    handleFieldsChange,
    hasFormErrors,
    hasChanges,
    submitting,
    handleSubmit,
  };
};
