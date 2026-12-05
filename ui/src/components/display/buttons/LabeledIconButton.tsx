import React from 'react';
import { Tooltip } from 'antd';
import {
  DEFAULT_COLORS,
  DISABLED_OPACITY,
  TOOLBAR_CONTROL,
  FONT_SIZE,
  FONT_WEIGHT,
  LINE_HEIGHT,
  MOTION,
  RADIUS,
  SPACING,
} from '../../../constants';
import { useMediaQuery } from '../../../hooks/layout';

export interface LabeledIconButtonColors {
  background: string;
  text: string;
  hoverBackground: string;
  disabledText: string;
}

interface LabeledIconButtonProps {
  icon: React.ComponentType<{ style?: React.CSSProperties }>;
  label: string;
  onClick?: () => void;
  disabled: boolean;
  /** Set by a parent that measures its own width; falls back to the viewport. */
  compact?: boolean;
  colors: LabeledIconButtonColors;
}

const ICON_STYLE: React.CSSProperties = { fontSize: FONT_SIZE.BASE, lineHeight: LINE_HEIGHT.NONE };

/** A toolbar button that drops its label to an icon with a tooltip when compact. */
const LabeledIconButton: React.FC<LabeledIconButtonProps> = ({
  icon: Icon,
  label,
  onClick,
  disabled,
  compact,
  colors,
}) => {
  const isViewportCompact = useMediaQuery(TOOLBAR_CONTROL.COMPACT_QUERY);
  const isCompact = compact ?? isViewportCompact;
  const style: React.CSSProperties = {
    all: 'unset',
    cursor: disabled ? 'not-allowed' : 'pointer',
    display: 'flex',
    alignItems: 'center',
    justifyContent: isCompact ? 'center' : undefined,
    gap: isCompact ? SPACING.NONE : SPACING.S6,
    height: TOOLBAR_CONTROL.HEIGHT,
    width: isCompact ? TOOLBAR_CONTROL.HEIGHT : undefined,
    boxSizing: 'border-box',
    padding: isCompact ? SPACING.NONE : TOOLBAR_CONTROL.PADDING,
    lineHeight: TOOLBAR_CONTROL.LINE_HEIGHT,
    borderRadius: RADIUS.SM,
    fontSize: FONT_SIZE.MD,
    fontWeight: FONT_WEIGHT.MEDIUM,
    border: 'none',
    backgroundColor: colors.background,
    color: disabled ? colors.disabledText : colors.text,
    transition: `all ${MOTION.BASE_MS}ms`,
    opacity: disabled ? DISABLED_OPACITY : 1,
  };

  // A disabled button keeps its look under the pointer.
  const hoverHandlers = disabled
    ? {}
    : {
        onMouseEnter: (e: React.MouseEvent<HTMLButtonElement>) => {
          e.currentTarget.style.backgroundColor = colors.hoverBackground;
          e.currentTarget.style.color = DEFAULT_COLORS.TEXT_ON_SURFACE;
        },
        onMouseLeave: (e: React.MouseEvent<HTMLButtonElement>) => {
          e.currentTarget.style.backgroundColor = colors.background;
          e.currentTarget.style.color = colors.text;
        },
      };

  const button = (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={isCompact ? label : undefined}
      style={style}
      {...hoverHandlers}
    >
      <Icon style={ICON_STYLE} />
      {!isCompact && <span>{label}</span>}
    </button>
  );

  // Without the label the icon alone has to carry the meaning.
  return isCompact ? <Tooltip title={label}>{button}</Tooltip> : button;
};

export default LabeledIconButton;
