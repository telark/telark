import React, { useState } from 'react';
import AnimationWrapper from '../../../../../../components/display/panels/slide-out/AnimationWrapper';
import { ExpandPanelButton } from '../../../../../../components/display/panels/slide-out';
import RoleForm from './RoleForm';
import type { RoleFormProps } from '../../../models';

const PANEL_WIDTH = 720;
const PANEL_WIDTH_EXPANDED = 1400;

interface RoleFormPanelProps extends Omit<RoleFormProps, 'expanded'> {
  open: boolean;
  onClose: () => void;
  title: string;
  primaryLabel: string;
  primaryLoading: boolean;
  primaryDisabled: boolean;
}

/** The expandable frame of the create and edit role panels. */
const RoleFormPanel: React.FC<Readonly<RoleFormPanelProps>> = ({
  open,
  onClose,
  title,
  primaryLabel,
  primaryLoading,
  primaryDisabled,
  ...formProps
}) => {
  const [expanded, setExpanded] = useState(false);

  return (
    <AnimationWrapper
      open={open}
      onClose={onClose}
      title={title}
      width={expanded ? PANEL_WIDTH_EXPANDED : PANEL_WIDTH}
      headerExtra={
        <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((prev) => !prev)} />
      }
      footer={{
        onCancel: onClose,
        onPrimary: () => formProps.form.submit(),
        primaryLabel,
        primaryLoading,
        primaryDisabled,
      }}
    >
      <RoleForm {...formProps} expanded={expanded} />
    </AnimationWrapper>
  );
};

export default RoleFormPanel;
