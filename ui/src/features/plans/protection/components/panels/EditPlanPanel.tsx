import React, { useCallback, useEffect, useMemo, useState } from 'react';
import type { FormInstance } from 'antd';
import { BUTTON_TEXTS, SLIDE_OUT } from '../../../../../constants';
import AnimationWrapper from '../../../../../components/display/panels/slide-out/AnimationWrapper';
import { ExpandPanelButton } from '../../../../../components/display/panels/slide-out';
import { PROTECTION_PLANS_CONSTANTS as PPC } from '../../constants/protectionPlans';
import PlanForm from '../shared/PlanForm';
import type { FormValues, PolicyEntry } from '../create';
import type { ProtectionPlan } from '../../models';
import { usePlanFormData } from '../../hooks/usePlanFormData';
import { usePlanNameCheck } from '../../hooks/usePlanNameCheck';
import { usePlanActions } from '../../hooks/usePlanActions';
import { usePlanFormState } from '../../hooks/usePlanFormState';
import { usePlanPolicies } from '../../hooks/usePlanPolicies';
import {
  buildPreparePayload,
  hasInvalidParams,
  planToFormValues,
  planToPolicies,
} from '../../utils/planFormValues';

const PANEL_WIDTH = 720;
const PANEL_WIDTH_EXPANDED = 1400;

interface EditPlanPanelProps {
  open: boolean;
  onClose: () => void;
  plan: ProtectionPlan;
  form: FormInstance<FormValues>;
}

const EditPlanPanel: React.FC<EditPlanPanelProps> = ({ open, onClose, plan, form }) => {
  const [expanded, setExpanded] = useState(false);
  const [attemptedSubmit, setAttemptedSubmit] = useState(false);
  const data = usePlanFormData(open);
  const { nameValidator, nameInvalid } = usePlanNameCheck(form, open, plan.name);

  const handleClose = useCallback(() => {
    setAttemptedSubmit(false);
    onClose();
  }, [onClose]);

  const { submitting, handleUpdate } = usePlanActions();

  const initialValues = useMemo<FormValues>(() => planToFormValues(plan), [plan]);
  const initialPolicies = useMemo<PolicyEntry[]>(() => planToPolicies(plan), [plan]);
  const { policies, setPolicies, handlePolicyParamChange } = usePlanPolicies(initialPolicies);

  // Captured once, when the panel opens. The details page polls the plan, so
  // seeding from the live `initialValues` would reset the form under the user.
  const [openValues] = useState<FormValues>(() => initialValues);

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue(openValues);
  }, [open, form, openValues]);

  const { hasFormErrors, hasChanges } = usePlanFormState({
    form,
    isEditMode: true,
    initialValues,
    initialPolicies,
    policies,
    enabled: open,
  });

  const handleFinish = useCallback(
    async (values: FormValues) => {
      const payload = buildPreparePayload({ values, policies });
      try {
        await handleUpdate(plan.id, payload);
        handleClose();
      } catch {
        // surfaced via message in hook
      }
    },
    [handleUpdate, handleClose, plan, policies],
  );

  const submitDisabled =
    !hasChanges ||
    nameInvalid ||
    policies.length === 0 ||
    hasInvalidParams(policies, data.templates) ||
    (attemptedSubmit && hasFormErrors);

  const handleSubmitClick = () => {
    setAttemptedSubmit(true);
    form.submit();
  };

  return (
    <AnimationWrapper
      open={open}
      onClose={handleClose}
      title={SLIDE_OUT.ENTITY_TITLE(PPC.PANELS.EDIT.TITLE, plan.name)}
      width={expanded ? PANEL_WIDTH_EXPANDED : PANEL_WIDTH}
      headerExtra={
        <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((p) => !p)} />
      }
      footer={{
        onCancel: handleClose,
        onPrimary: handleSubmitClick,
        primaryLabel: BUTTON_TEXTS.SAVE_CHANGES,
        primaryLoading: submitting,
        primaryDisabled: submitDisabled,
      }}
    >
      <PlanForm
        form={form}
        initialValues={initialValues}
        policies={policies}
        onPoliciesChange={setPolicies}
        onPolicyParamChange={handlePolicyParamChange}
        onSubmit={handleFinish}
        mode="edit"
        nameValidator={nameValidator}
        plan={plan}
        validateTrigger={attemptedSubmit ? 'onChange' : 'onSubmit'}
        {...data}
      />
    </AnimationWrapper>
  );
};

export default EditPlanPanel;
