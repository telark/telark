import React from 'react';
import { SPACING } from '../../../../../constants';

const COLUMN_STYLE: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  gap: SPACING.MD,
  width: '100%',
};

const TOOLBAR_STYLE: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  flexWrap: 'wrap',
  gap: SPACING.MD,
  width: '100%',
  boxSizing: 'border-box',
  margin: SPACING.NONE,
  padding: SPACING.NONE,
};

const CONTENT_STYLE: React.CSSProperties = {
  width: '100%',
  margin: SPACING.NONE,
  padding: SPACING.NONE,
  boxSizing: 'border-box',
};

export interface AssignmentPanelBodyProps {
  /** The search row above the list; none when the viewer can't read the list it filters. */
  toolbar?: React.ReactNode;
  children: React.ReactNode;
}

/** The body of a manage roles, groups or members panel: its search row, then its list. */
const AssignmentPanelBody: React.FC<AssignmentPanelBodyProps> = ({ toolbar, children }) => (
  <div style={COLUMN_STYLE}>
    {toolbar ? <div style={TOOLBAR_STYLE}>{toolbar}</div> : null}
    <div style={CONTENT_STYLE}>{children}</div>
  </div>
);

export default AssignmentPanelBody;
