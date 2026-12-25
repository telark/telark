import React, { useState } from 'react';
import type { FormInstance } from 'antd';
import {
  SlideOutPanel,
  ExpandPanelButton,
} from '../../../../../components/display/panels/slide-out';
import { ActionConfirmModal } from '../../../../../components/display/modal';
import { SLIDE_OUT } from '../../../../../constants';
import { CapitalizeFirstLetter } from '../../../../../utils/helpers/format';
import { useGrantConfirm } from '../../hooks/useGrantConfirm';
import type { AssignmentPanelWidth } from '../../constants/assignmentPanel';
import AssignmentPanelBody from './AssignmentPanelBody';

type FormValues = Record<string, unknown>;

/** The confirm shown before removing one assigned item from its card (`ActionConfirmModal` props). */
export interface AssignmentDeassignModal {
  open: boolean;
  onClose: () => void;
  onConfirm: () => Promise<void>;
  loading: boolean;
  /** The item being removed, capitalized in the question. */
  resourceName: string | undefined;
  title: string;
  action: string;
  resourceType: string;
  confirmText: string;
  cancelText?: string;
}

export interface AssignmentPanelProps {
  open: boolean;
  onClose: () => void;
  /** The panel title, followed by the capitalized `entityName`. */
  title: string;
  entityName: string;
  width: AssignmentPanelWidth;
  offsetX?: number;
  toolbar?: React.ReactNode;
  children: React.ReactNode;
  form: FormInstance;
  initialValues: FormValues;
  submitButtonText: string;
  loading: boolean;
  disabled: boolean;
  /** The roles a save grants and to whom (the entity by default): the save waits for the
   * confirm they may need. */
  grantFor: (values: FormValues) => { roleIds: string[]; target?: string };
  onSubmit: (values: FormValues) => Promise<void>;
  deassign: AssignmentDeassignModal;
  /** Rendered next to the panel, such as its filter panel. */
  overlay?: React.ReactNode;
}

/** The frame of a manage roles, groups or members panel: expandable panel, its confirms. */
const AssignmentPanel: React.FC<Readonly<AssignmentPanelProps>> = ({
  title,
  entityName,
  width,
  toolbar,
  children,
  grantFor,
  onSubmit,
  deassign,
  overlay,
  ...panel
}) => {
  const [expanded, setExpanded] = useState(false);
  const panelWidth = expanded ? width.EXPANDED : width.COLLAPSED;
  const { confirmGrant, modal: grantConfirmModal } = useGrantConfirm(panelWidth);
  const entityLabel = CapitalizeFirstLetter(entityName);

  const submit = (values: FormValues) => {
    const { roleIds, target = entityLabel } = grantFor(values);
    return confirmGrant(roleIds, target, () => onSubmit(values));
  };

  return (
    <>
      <SlideOutPanel
        {...panel}
        title={SLIDE_OUT.ENTITY_TITLE(title, entityLabel)}
        width={panelWidth}
        headerExtra={
          <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((prev) => !prev)} />
        }
        formContent={<AssignmentPanelBody toolbar={toolbar}>{children}</AssignmentPanelBody>}
        onSubmit={submit}
        onCancel={panel.onClose}
      />
      {overlay}
      <ActionConfirmModal
        {...deassign}
        resourceName={CapitalizeFirstLetter(deassign.resourceName ?? '')}
        getContainer={() => document.body}
        offsetRight={panelWidth}
      />
      {grantConfirmModal}
    </>
  );
};

export default AssignmentPanel;
