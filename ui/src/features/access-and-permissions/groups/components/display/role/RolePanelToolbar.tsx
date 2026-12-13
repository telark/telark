import React from 'react';
import { FilterButton } from '../../../../../../components/display/buttons';
import { SearchInput } from '../../../../../../components/display/inputs';
import { SPACING } from '../../../../../../constants';
import { ATTACHED_ROLES_CONSTANTS as ARC } from '../../../constants';
import { USERS_CONSTANTS as UC } from '../../../../users/constants';

const ACTIONS_STYLE: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: SPACING.XS,
  flexShrink: 0,
};

interface RolePanelToolbarProps {
  searchTerm: string;
  onSearchChange: (value: string) => void;
  onFilterClick: () => void;
  filterDisabled: boolean;
  /** The view toggles, before the filter button. */
  children: React.ReactNode;
}

/** The search row of a panel that picks roles. */
const RolePanelToolbar: React.FC<RolePanelToolbarProps> = ({
  searchTerm,
  onSearchChange,
  onFilterClick,
  filterDisabled,
  children,
}) => (
  <>
    <SearchInput
      value={searchTerm}
      onChange={onSearchChange}
      placeholder={UC.LABELS.PANELS.MANAGE_ROLE.SEARCH_PLACEHOLDER}
      minWidth={ARC.SEARCH_MIN_WIDTH}
      block
    />
    <div style={ACTIONS_STYLE}>
      {children}
      <FilterButton onClick={onFilterClick} disabled={filterDisabled} />
    </div>
  </>
);

export default RolePanelToolbar;
