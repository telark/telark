import React from 'react';
import { SPACING, UNSTYLED_BUTTON, Z_INDEX } from '../../../constants';

interface ClickTargetButtonProps {
  label: string;
  // Where the row's border box sits from its padding box, so the focus ring traces the row's edge.
  inset?: React.CSSProperties['inset'];
  borderRadius?: React.CSSProperties['borderRadius'];
}

// The keyboard control of a clickable row that holds other controls, which a button can't wrap. It
// lets the pointer through, and its click (Enter or Space) bubbles to the row's own handler.
const ClickTargetButton: React.FC<ClickTargetButtonProps> = ({
  label,
  inset = SPACING.NONE,
  borderRadius,
}) => (
  <button
    type="button"
    aria-label={label}
    style={{
      ...UNSTYLED_BUTTON,
      position: 'absolute',
      inset,
      margin: SPACING.NONE,
      borderRadius,
      zIndex: Z_INDEX.CLICK_TARGET,
      pointerEvents: 'none',
    }}
  />
);

export default ClickTargetButton;
