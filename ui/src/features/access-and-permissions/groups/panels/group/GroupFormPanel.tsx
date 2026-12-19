import React from 'react';
import { SlideOutPanel } from '../../../../../components/display/panels/slide-out';
import { BUTTON_TEXTS } from '../../../../../constants';
import { GROUPS_CONSTANTS as GC } from '../../constants';
import GroupFormFields from '../../components/display/shared/GroupFormFields';
import { useGroupFormPanel } from '../../hooks';
import type { GroupPanelProps } from '../../models';

/** Creates a group, or edits `editingGroup` when given. */
const GroupFormPanel: React.FC<Readonly<GroupPanelProps>> = ({
  open,
  onClose,
  editingGroup,
  form,
}) => {
  const {
    isEditMode,
    initialValues,
    nameValidator,
    normalizeName,
    categoryOptions,
    handleValuesChange,
    handleFieldsChange,
    hasFormErrors,
    hasChanges,
    submitting,
    handleSubmit,
  } = useGroupFormPanel({ open, editingGroup, form, onClose });

  return (
    <SlideOutPanel
      open={open}
      onClose={onClose}
      title={isEditMode ? GC.LABELS.PANELS.EDIT.TITLE : GC.LABELS.FORM.TITLE}
      formContent={
        <GroupFormFields
          nameValidator={nameValidator}
          normalizeName={normalizeName}
          categoryOptions={categoryOptions}
        />
      }
      onSubmit={handleSubmit}
      onCancel={onClose}
      submitButtonText={isEditMode ? BUTTON_TEXTS.SAVE_CHANGES : GC.LABELS.FORM.BUTTON_TEXT}
      loading={submitting}
      disabled={hasFormErrors || !hasChanges}
      form={form}
      initialValues={initialValues}
      onValuesChange={handleValuesChange}
      onFieldsChange={handleFieldsChange}
    />
  );
};

export default GroupFormPanel;
