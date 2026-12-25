const SCOPES = {
  GROUPS: 'groups',
  ROLES: 'roles',
  PLAN_KINDS: 'plan-kinds',
  PLAN_ENVIRONMENTS: 'plan-environments',
  PLAN_TAGS: 'plan-tags',
} as const;

export type CategoryScope = (typeof SCOPES)[keyof typeof SCOPES];

type CategoryTabMode = 'rbac' | 'plans';

// `requires` names the mode a tab exists in: RBAC for groups and roles, protection plans for the plan types.
const PAGE_TABS: {
  value: CategoryScope;
  label: string;
  featureName: string;
  requires: CategoryTabMode;
}[] = [
  { value: SCOPES.GROUPS, label: 'Groups', featureName: 'Group categories', requires: 'rbac' },
  { value: SCOPES.ROLES, label: 'Roles', featureName: 'Role categories', requires: 'rbac' },
  { value: SCOPES.PLAN_KINDS, label: 'Plan kinds', featureName: 'Plan kinds', requires: 'plans' },
  {
    value: SCOPES.PLAN_ENVIRONMENTS,
    label: 'Plan environments',
    featureName: 'Plan environments',
    requires: 'plans',
  },
  { value: SCOPES.PLAN_TAGS, label: 'Plan tags', featureName: 'Plan tags', requires: 'plans' },
];

const TYPES = {
  BUILT_IN: 'built-in',
  CUSTOM: 'custom',
} as const;

const buildLabels = ({
  noun,
  plural,
  example,
}: {
  noun: string;
  plural: string;
  example: string;
}) => {
  const lower = noun.toLowerCase();
  return {
    COLUMNS: {
      NAME: `${noun} Name`,
      TYPE: 'Type',
      SCOPE: 'Scope',
      CREATED: 'Creation Date',
    },
    TYPES: {
      BUILT_IN: 'Built-in',
      CUSTOM: 'Custom',
    },
    ACTIONS: {
      EDIT: 'Edit',
      DELETE: 'Delete',
      EDIT_PERMISSION_DENIED_TOOLTIP: `You do not have permission to edit ${plural}`,
      DELETE_PERMISSION_DENIED_TOOLTIP: `You do not have permission to delete ${plural}`,
      DELETE_MODAL_TITLE: `Delete ${noun}`,
      DELETE_MODAL_OK: 'Delete',
    },
    MESSAGES: {
      DELETED: `${noun} deleted successfully`,
      DELETE_FAILED: `Failed to delete ${lower}`,
      CATEGORY_CREATED: (name: string) => `${noun} "${name}" created`,
      CATEGORY_CREATE_FAILED: `Failed to create ${lower}`,
      CATEGORY_UPDATED: (name: string) => `${noun} "${name}" updated`,
      CATEGORY_UPDATE_FAILED: `Failed to update ${lower}`,
      CATEGORY_DELETED: `${noun} deleted successfully`,
      CATEGORY_DELETE_FAILED: `Failed to delete ${lower}`,
    },
    PANELS: {
      ADD_CATEGORY: {
        TITLE: `Create ${noun}`,
        SUBMIT_BUTTON: `Create ${noun}`,
        NAME_LABEL: `${noun} Name`,
        NAME_PLACEHOLDER: example,
        NAME_REQUIRED_MESSAGE: `${noun} name is required`,
        NAME_EMPTY_MESSAGE: `${noun} name cannot be empty`,
        NAME_EXISTS_MESSAGE: `A ${lower} with this name already exists`,
        CANCEL: 'Cancel',
      },
      EDIT_CATEGORY: {
        TITLE: `Edit ${noun}`,
        NAME_LABEL: `${noun} Name`,
        NAME_PLACEHOLDER: example,
        NAME_REQUIRED_MESSAGE: `${noun} name is required`,
        NAME_EMPTY_MESSAGE: `${noun} name cannot be empty`,
        NAME_EXISTS_MESSAGE: `A ${lower} with this name already exists`,
        CANCEL: 'Cancel',
      },
    },
    TOOLBAR: {
      MANAGE_CATEGORIES: {
        BUTTON_LABEL: 'Manage Categories',
        VIEW_CATEGORIES: 'View Categories',
        ADD_CATEGORY: `Create ${noun}`,
        VIEW_CATEGORIES_DISABLED_TOOLTIP: 'You do not have permission to view categories',
        ADD_CATEGORY_DISABLED_TOOLTIP: `You do not have permission to create ${plural}`,
      },
    },
    RESOURCE_TYPE: lower,
    NOUN: noun,
    PLURAL: plural,
    EMPTY: `No ${plural} yet`,
  };
};

const LABELS = buildLabels({
  noun: 'Category',
  plural: 'categories',
  example: 'e.g. Engineering, Operations',
});

const LABELS_BY_SCOPE: Partial<Record<string, typeof LABELS>> = {
  [SCOPES.PLAN_KINDS]: buildLabels({
    noun: 'Kind',
    plural: 'kinds',
    example: 'e.g. QA, Release',
  }),
  [SCOPES.PLAN_ENVIRONMENTS]: buildLabels({
    noun: 'Environment',
    plural: 'environments',
    example: 'e.g. Production, Staging',
  }),
  [SCOPES.PLAN_TAGS]: buildLabels({
    noun: 'Tag',
    plural: 'tags',
    example: 'e.g. Compliance, Security',
  }),
};

export const labelsFor = (scope: string): typeof LABELS => LABELS_BY_SCOPE[scope] ?? LABELS;

export const CATEGORIES_CONSTANTS = {
  SCOPES,
  TYPES,
  LABELS,
  PAGE: {
    SUBTITLES: {
      ALL: 'Organize groups, roles and protection plans.',
      RBAC: 'Organize groups and roles.',
      PLANS: 'Organize protection plans.',
    },
    TYPE_PARAM: 'type',
    TABS: PAGE_TABS,
  },
  KEYS: {
    NAME: 'name',
    TYPE: 'type',
    SCOPE: 'scope',
    CREATED_AT: 'creationDate',
    ACTIONS: 'actions',
  } as const,
  SIZES: {
    COLUMNS: {
      NAME: 320,
      TYPE: 160,
      SCOPE: 160,
      CREATED: 180,
      ACTIONS: 120,
    },
    TOOLBAR_COMPACT_WIDTH: { DEFAULT: 760, BULK: 760 },
  },
  ERROR_MESSAGES: {
    CLIENT: {
      FETCH_CATEGORIES_BY_SCOPE_FAILED: (scope: string) =>
        `Failed to fetch categories for scope: ${scope}`,
      CREATE_CATEGORY_FAILED: (name: string) => `Failed to create category: ${name}`,
      UPDATE_CATEGORY_FAILED: (id: string) => `Failed to update category: ${id}`,
      DELETE_CATEGORY_FAILED: (id: string) => `Failed to delete category: ${id}`,
    },
  },
} as const;
