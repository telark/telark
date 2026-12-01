import React from 'react';
import { SearchOutlined, CloseOutlined } from '@ant-design/icons';
import { DEFAULT_COLORS } from '../../../constants';
import LabeledIconButton, { type LabeledIconButtonColors } from './LabeledIconButton';

interface SearchButtonProps {
  onClick?: () => void;
  label?: string;
  disabled?: boolean;
  active?: boolean;
  /** Set by a parent that measures its own width; falls back to the viewport. */
  compact?: boolean;
}

const INACTIVE_COLORS: LabeledIconButtonColors = {
  background: 'transparent',
  text: DEFAULT_COLORS.TEXT_MUTED,
  hoverBackground: DEFAULT_COLORS.SURFACE_WHITE,
  disabledText: DEFAULT_COLORS.TEXT_DISABLED,
};

const ACTIVE_COLORS: LabeledIconButtonColors = {
  ...INACTIVE_COLORS,
  background: DEFAULT_COLORS.SURFACE_WHITE,
  text: DEFAULT_COLORS.TEXT_ON_SURFACE,
};

const SearchButton: React.FC<SearchButtonProps> = ({
  onClick,
  label = 'Search',
  disabled = false,
  active = false,
  compact,
}) => (
  <LabeledIconButton
    icon={active ? CloseOutlined : SearchOutlined}
    label={label}
    onClick={onClick}
    disabled={disabled}
    compact={compact}
    colors={active ? ACTIVE_COLORS : INACTIVE_COLORS}
  />
);

export default SearchButton;
