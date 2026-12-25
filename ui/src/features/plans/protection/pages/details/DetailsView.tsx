import React, { memo, useCallback, useMemo, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Form } from 'antd';
import FullPageLoader from '../../../../../components/display/views/FullPageLoader';
import { APP_ROUTES, HEADER_LAYOUT, SHARED_DETAILS_CONSTANTS } from '../../../../../constants';
import { LIST_PAGE } from '../../../../../constants/shared/pages';
import { DataViewError, PageContainer } from '../../../../../components/shared';
import { usePlanDetails } from '../../hooks/usePlanDetails';
import { usePlanLifecycleActions } from '../../hooks/usePlanLifecycleActions';
import { PROTECTION_PLANS_CONSTANTS as PPC } from '../../constants/protectionPlans';
import DuplicatePlanPanel from '../../components/panels/DuplicatePlanPanel';
import EditPlanPanel from '../../components/panels/EditPlanPanel';
import type { FormValues } from '../../components/create';
import ProtectionPlanDetailsEmpty from './Empty';
import ProtectionPlanDetailsContent from './Content';

const ProtectionPlanDetailsView: React.FC = memo(() => {
  const { name } = useParams<{ name: string }>();
  const decodedName = name ? decodeURIComponent(name) : undefined;
  const navigate = useNavigate();
  const { details, error, refresh, notFound } = usePlanDetails(decodedName);
  const [editForm] = Form.useForm<FormValues>();

  const [duplicatePanelOpen, setDuplicatePanelOpen] = useState(false);
  const [editPanelOpen, setEditPanelOpen] = useState(false);
  const {
    canceling,
    reactivating,
    deleting,
    approving,
    rejecting,
    openConfirm,
    openDecision,
    renderModals,
  } = usePlanLifecycleActions(() => navigate(APP_ROUTES.PROTECTION_PLANS));

  const breadcrumbItems = useMemo(
    () => [
      {
        label: PPC.LABELS.BREADCRUMBS.ROOT,
        onClick: () => navigate(APP_ROUTES.PROTECTION_PLANS),
      },
      { label: details?.name || decodedName || '' },
    ],
    [details?.name, decodedName, navigate],
  );

  const handleOpenDuplicate = useCallback(() => {
    setDuplicatePanelOpen(true);
  }, []);

  const handleOpenEdit = useCallback(() => {
    setEditPanelOpen(true);
  }, []);

  const handleCloseEdit = useCallback(() => {
    setEditPanelOpen(false);
    editForm.resetFields();
  }, [editForm]);

  if (error && !details) {
    return (
      <div style={SHARED_DETAILS_CONSTANTS.STATES.ERROR_CONTAINER}>
        <DataViewError
          variant="fullPage"
          title={PPC.LABELS.DETAIL_PAGE.LOADING_ERROR}
          message={error}
          onRetry={refresh}
        />
      </div>
    );
  }
  if (notFound) {
    return <ProtectionPlanDetailsEmpty />;
  }
  // Until the plan is known: the route's spinner, in its place.
  if (!details) {
    return <FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT} />;
  }

  return (
    <>
      <PageContainer
        breadcrumbs={breadcrumbItems}
        subtitle={PPC.LABELS.DETAIL_PAGE.SUBTITLE}
        gap={LIST_PAGE.CONTENT_GAP_PX}
      >
        {/* The list pages' subheader slot, empty here, so the status row lands where their toolbar does. */}
        <div aria-hidden style={{ height: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX }} />
        <ProtectionPlanDetailsContent
          plan={details}
          duplicating={duplicatePanelOpen}
          editing={editPanelOpen}
          canceling={canceling}
          reactivating={reactivating}
          approving={approving}
          rejecting={rejecting}
          deleting={deleting}
          onDuplicate={handleOpenDuplicate}
          onEdit={handleOpenEdit}
          onCancel={() => openConfirm('cancel')}
          onReactivate={() => openConfirm('reactivate')}
          onApprove={() => openDecision('approved')}
          onReject={() => openDecision('rejected')}
          onDelete={() => openConfirm('delete')}
        />
      </PageContainer>

      {renderModals(details)}
      <DuplicatePlanPanel
        key={`duplicate-${details.id}`}
        open={duplicatePanelOpen}
        onClose={() => setDuplicatePanelOpen(false)}
        plan={details}
      />
      {editPanelOpen && (
        <EditPlanPanel
          key={`edit-${details.id}`}
          open={editPanelOpen}
          onClose={handleCloseEdit}
          plan={details}
          form={editForm}
        />
      )}
    </>
  );
});

ProtectionPlanDetailsView.displayName = 'ProtectionPlanDetailsView';

export default ProtectionPlanDetailsView;
