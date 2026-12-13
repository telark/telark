import { DEFAULT_COLORS } from '../shared/colors';
import { BETA_TAG_TEXT } from '../shared/common';

export const MENU_LABELS = {
  HOME: 'Home',
  APPLICATIONS: 'Applications',
  INSIGHTS: 'Insights',
  IMAGES: 'Inventory',
  INSIGHTS_ATTENTION: (count: number) =>
    `${count} ${count === 1 ? 'incident needs' : 'incidents need'} attention`,
  USERS: 'Members',
  GROUPS: 'Groups',
  ROLES: 'Roles',
  CATEGORIES: 'Categories',
  PROTECTION_PLANS: 'Protection plans',
  SETTINGS: 'Settings',
  OPERATIONS: 'Apps and protection',
  ADMINISTRATION: 'Access and setup',
} as const;

// Under each icon on the phone rail, where no hover can show the name: short enough for its width.
export const MENU_RAIL_LABELS = {
  HOME: MENU_LABELS.HOME,
  APPLICATIONS: 'Apps',
  PROTECTION_PLANS: 'Plans',
  INSIGHTS: MENU_LABELS.INSIGHTS,
  IMAGES: MENU_LABELS.IMAGES,
  USERS: MENU_LABELS.USERS,
  GROUPS: MENU_LABELS.GROUPS,
  ROLES: MENU_LABELS.ROLES,
  CATEGORIES: MENU_LABELS.CATEGORIES,
  SETTINGS: MENU_LABELS.SETTINGS,
} as const;

// Tags after a label in the expanded sidebar, each read by its own button's tag: drop the entry
// and that prop once the feature leaves beta. Amber, as the Settings Beta badge.
export const MENU_TAGS = {
  IMAGES: { text: BETA_TAG_TEXT, color: DEFAULT_COLORS.WARNING },
} as const;
