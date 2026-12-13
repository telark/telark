import React from 'react';
import { FilterOutlined } from '@ant-design/icons';
import { BUTTON_COLORS } from '../../../constants';
import LabeledIconButton, { type LabeledIconButtonColors } from './LabeledIconButton';

interface FilterButtonProps {
  onClick?: () => void;
  label?: string;
  disabled?: boolean;
  /** Set by a parent that measures its own width; falls back to the viewport. */
  compact?: boolean;
}

const COLORS: LabeledIconButtonColors = {
  background: 'transparent',
  text: BUTTON_COLORS.MUTED_TEXT,
  hoverBackground: BUTTON_COLORS.TOOLBAR_HOVER_BG,
  disabledText: BUTTON_COLORS.TOOLBAR_DISABLED_TEXT,
};

const FilterButton: React.FC<FilterButtonProps> = ({
  onClick,
  label = 'Filter',
  disabled = false,
  compact,
}) => (
  <LabeledIconButton
    icon={FilterOutlined}
    label={label}
    onClick={onClick}
    disabled={disabled}
    compact={compact}
    colors={COLORS}
  />
);

export default FilterButton;
