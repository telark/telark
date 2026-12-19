export interface AssignmentPanelWidth {
  COLLAPSED: number;
  EXPANDED: number;
}

/** Collapsed and expanded widths of the assignment panels; role lists get the wider pair. */
export const ASSIGNMENT_PANEL_WIDTH = {
  LIST: { COLLAPSED: 600, EXPANDED: 900 },
  ROLES: { COLLAPSED: 650, EXPANDED: 960 },
} as const satisfies Record<string, AssignmentPanelWidth>;
