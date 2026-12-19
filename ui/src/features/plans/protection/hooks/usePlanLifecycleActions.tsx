import { useState } from 'react';
import { useDispatch } from 'react-redux';
import { App as AntdApp } from 'antd';
import { ActionConfirmModal } from '../../../../components/display/modal';
import ReactivatePlanModal from '../components/shared/ReactivatePlanModal';
import DeletePlanModal from '../components/shared/DeletePlanModal';
import ApprovalDecisionModal from '../components/shared/ApprovalDecisionModal';
import { cancelPlanThunk, decidePlanThunk, deletePlanThunk, reactivatePlanThunk } from '../store';
import { PROTECTION_PLANS_CONSTANTS as PPC } from '../constants/protectionPlans';
import type { AppDispatch } from '../../../../store';
import type { PlanApprovalDecision, ProtectionPlan } from '../models';

type ConfirmAction = 'cancel' | 'reactivate' | 'delete';

const LABELS = PPC.LABELS.ACTIONS;

/** Cancel, reactivate, delete and approve or reject one plan, with their confirm modals. */
export const usePlanLifecycleActions = (onDeleted?: () => void) => {
  const dispatch: AppDispatch = useDispatch();
  const { message } = AntdApp.useApp();
  const [confirm, setConfirm] = useState<ConfirmAction | null>(null);
  const [pending, setPending] = useState<ConfirmAction | PlanApprovalDecision | null>(null);
  const [decisionOpen, setDecisionOpen] = useState(false);
  // Kept after close so the fading modal does not flip between approve and reject copy.
  const [lastDecision, setLastDecision] = useState<PlanApprovalDecision>('approved');

  const run = async (
    action: ConfirmAction | PlanApprovalDecision,
    request: () => Promise<unknown>,
    success: string,
    onDone: () => void,
  ) => {
    setPending(action);
    try {
      await request();
      message.success(success);
      onDone();
    } catch (err: unknown) {
      message.error(typeof err === 'string' && err ? err : LABELS.ERRORS[action]);
    } finally {
      setPending(null);
    }
  };

  const openDecision = (decision: PlanApprovalDecision) => {
    setLastDecision(decision);
    setDecisionOpen(true);
  };

  const closeConfirm = () => setConfirm(null);

  const renderModals = (plan: ProtectionPlan) => {
    const approved = lastDecision === 'approved';
    return (
      <>
        <DeletePlanModal
          open={confirm === 'delete'}
          planName={plan.name}
          loading={pending === 'delete'}
          onClose={closeConfirm}
          onConfirm={(keepReports: boolean) =>
            run(
              'delete',
              () => dispatch(deletePlanThunk({ planId: plan.id, keepReports })).unwrap(),
              LABELS.DELETE_SUCCESS(plan.name),
              () => {
                closeConfirm();
                onDeleted?.();
              },
            )
          }
        />
        <ActionConfirmModal
          open={confirm === 'cancel'}
          onClose={closeConfirm}
          onConfirm={() =>
            run(
              'cancel',
              () => dispatch(cancelPlanThunk({ planId: plan.id })).unwrap(),
              LABELS.CANCEL_SUCCESS(plan.name),
              closeConfirm,
            )
          }
          title={PPC.LABELS.DETAIL_PAGE.ACTIONS.CANCEL_MODAL_TITLE}
          action="cancel"
          resourceName={plan.name}
          resourceType="protection plan"
          confirmText={PPC.LABELS.DETAIL_PAGE.ACTIONS.CANCEL_MODAL_OK}
          loading={pending === 'cancel'}
          getContainer={() => document.body}
        />
        <ReactivatePlanModal
          open={confirm === 'reactivate'}
          planName={plan.name}
          repeating={plan.timeMode === 'repeating'}
          loading={pending === 'reactivate'}
          onClose={closeConfirm}
          onConfirm={() =>
            run(
              'reactivate',
              () => dispatch(reactivatePlanThunk({ planId: plan.id })).unwrap(),
              LABELS.REACTIVATE_SUCCESS(plan.name),
              closeConfirm,
            )
          }
        />
        <ApprovalDecisionModal
          open={decisionOpen}
          decision={lastDecision}
          plan={plan}
          loading={pending === 'approved' || pending === 'rejected'}
          onClose={() => setDecisionOpen(false)}
          onConfirm={(comment: string) =>
            run(
              lastDecision,
              () =>
                dispatch(
                  decidePlanThunk({
                    planId: plan.id,
                    decision: lastDecision,
                    comment: comment || undefined,
                    requestedAt: plan.approval?.requestedAt ?? '',
                  }),
                ).unwrap(),
              approved ? LABELS.APPROVE_SUCCESS(plan.name) : LABELS.REJECT_SUCCESS(plan.name),
              () => setDecisionOpen(false),
            )
          }
        />
      </>
    );
  };

  return {
    canceling: pending === 'cancel',
    reactivating: pending === 'reactivate',
    deleting: pending === 'delete',
    approving: pending === 'approved',
    rejecting: pending === 'rejected',
    modalOpen: confirm !== null || decisionOpen,
    openConfirm: setConfirm,
    openDecision,
    renderModals,
  };
};
