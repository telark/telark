import { DROPDOWN_EMPTY, INPUT_LIMITS } from '../../../../constants';
import { pluralize } from '../../../../utils/helpers/format';

export const GROUPS_CONSTANTS = {
  LABELS: {
    HEADER_TITLE: 'Groups',
    HEADER_SUBTITLE: 'Manage existing groups',
    MESSAGES: {
      CREATED: (name: string) => `Group "${name}" created`,
      UPDATED: (name: string) => `Group "${name}" updated`,
      DELETED: 'Group deleted successfully',
      CREATE_FAILED: 'Failed to create group',
      UPDATE_FAILED: 'Failed to update group',
      DELETE_FAILED: 'Failed to delete group',
      NO_GROUPS_TITLE: 'No groups yet',
      NO_GROUPS_DESCRIPTION:
        'Create your first group to get started. Groups organize members who share roles and permissions.',
      LOADING_ROLES: 'Loading roles...',
      NO_ROLES_AVAILABLE: 'No roles available',
      NO_ASSIGNED_ROLES: 'No roles assigned yet',
      ROLE_DEASSIGNED: (roleName: string) => `Role "${roleName}" was removed from group`,
      LOADING_MEMBERS: 'Loading members...',
      NO_MEMBERS_AVAILABLE: 'No members available',
      NO_ASSIGNED_MEMBERS: 'No members assigned yet',
      MEMBER_DEASSIGNED: (memberName: string) => `Member "${memberName}" was removed from group`,
      MEMBER_DEASSIGN_FAILED: 'Failed to remove member from group',
    },
    COLUMNS: {
      NAME: 'Group Name',
      DESCRIPTION: 'Description',
      CATEGORY: 'Category',
      CREATED: 'Creation Date',
      LAST_UPDATE: 'Last Updated',
      CREATED_BY: 'Created By',
      LAST_UPDATED_BY: 'Last Updated By',
      MEMBERS: 'Members',
    },
    ACTIONS: {
      VIEW_MEMBER: 'View member',
      VIEW_ROLE: 'View role',
      EDIT: 'Edit',
      EDIT_DISABLED_TOOLTIP: 'You do not have permission to edit groups',
      DELETE: 'Delete',
      DELETE_DISABLED_TOOLTIP: 'You do not have permission to delete groups',
      CREATE_DISABLED_TOOLTIP: 'You do not have permission to create groups',
      ATTACH_ROLE_DISABLED_TOOLTIP: 'You do not have permission to attach roles',
      REMOVE_MEMBER_DISABLED_TOOLTIP: 'You do not have permission to remove members',
      ADD_MEMBER_DISABLED_TOOLTIP: 'You do not have permission to add members',
      REMOVE_ROLE_DISABLED_TOOLTIP: 'You do not have permission to remove roles',
      MANAGE_ROLES_DISABLED_TOOLTIP: 'You do not have permission to manage roles',
      MANAGE_MEMBERS_DISABLED_TOOLTIP: 'You do not have permission to manage members',
      BULK_DELETE: 'Bulk Delete',
      MANAGE_ROLES: 'Manage Roles',
      MANAGE_MEMBERS: 'Manage Members',
      DELETE_MODAL_TITLE: 'Delete Group',
      DELETE_IMPACT: (members: number, roles: number) =>
        `It has ${pluralize(members, 'member')} and ${pluralize(roles, 'role')}. Members lose the access this group grants.`,
      BULK_DELETE_MODAL_TITLE: 'Delete Groups',
      BULK_DELETE_RESOURCE: (count: number) => pluralize(count, 'group'),
      DELETE_MODAL_OK: 'Delete',
      BULK_DELETE_LOADING: (count: number) => `Deleting ${pluralize(count, 'group')}...`,
      BULK_DELETE_SUCCESS: (count: number) => `${pluralize(count, 'group')} deleted successfully`,
      BULK_DELETE_FAILED: 'Failed to delete some groups',
      DEASSIGN_ROLE_MODAL_TITLE: 'Remove Role',
      DEASSIGN_ROLE_MODAL_ACTION: 'Remove',
      DEASSIGN_ROLE_MODAL_CONFIRM: 'Remove',
      DEASSIGN_ROLE_RESOURCE_TYPE: 'role',
      DEASSIGN_MEMBER_MODAL_TITLE: 'Remove Member',
      DEASSIGN_MEMBER_MODAL_ACTION: 'Remove',
      DEASSIGN_MEMBER_MODAL_CONFIRM: 'Remove',
      DEASSIGN_MEMBER_RESOURCE_TYPE: 'member',
    },
    FORM: {
      TITLE: 'Create Group',
      BUTTON_TEXT: 'Create Group',
      FIELDS: {
        NAME_LABEL: 'Group Name',
        NAME_PLACEHOLDER: 'e.g. development-team',
        DESCRIPTION_LABEL: 'Description',
        DESCRIPTION_PLACEHOLDER: 'e.g. Group for development team members',
        CATEGORY_LABEL: 'Category',
        CATEGORY_EMPTY: DROPDOWN_EMPTY.NONE_FOUND('categories'),
        CATEGORY_PLACEHOLDER: 'Select a category',
        NAME_VALIDATION: {
          MIN_LENGTH: INPUT_LIMITS.GROUP_NAME.MIN,
          MAX_LENGTH: INPUT_LIMITS.GROUP_NAME.MAX,
          DUPLICATE_ERROR: 'A group with this name already exists',
          INVALID_CHARS_ERROR:
            'Group name can only contain letters, numbers, hyphens (-), and underscores (_)',
          LENGTH_ERROR: (min: number, max: number) =>
            `Group name must be between ${min} and ${max} characters`,
        },
      },
    },
    PANELS: {
      VIEW: {
        TITLE: 'Group Details',
        TABS: {
          MEMBERS: 'Members',
          ROLES: 'Roles',
        },
      },
      EDIT: {
        TITLE: 'Edit Group',
      },
      ATTACH_ROLES: {
        TITLE: 'Manage Roles',
        SUBMIT_BUTTON: 'Update roles',
        SHOW_ASSIGNED_BUTTON: 'Assigned',
        SHOW_ASSIGNED_TOOLTIP: 'View roles assigned to this group',
      },
      ASSIGN_MEMBERS: {
        TITLE: 'Manage Members',
        SUBMIT_BUTTON: 'Update members',
        SEARCH_PLACEHOLDER: 'Search members by username or email...',
        SHOW_ASSIGNED_BUTTON: 'Assigned',
        SHOW_ASSIGNED_TOOLTIP: 'View members assigned to this group',
      },
    },
    VIEW_LABELS: {
      CATEGORY: 'Category',
      CREATION_DATE: 'Creation Date',
      LAST_UPDATE: 'Last Update',
      CREATED_BY: 'Created By',
      LAST_UPDATED_BY: 'Last Updated By',
    },
    FILTER: {
      LABELS: {
        BY_CREATION_DATE: 'By creation date',
        BY_TYPE: 'By type',
        BY_CATEGORY: 'By category',
        BY_VALIDITY: 'By validity',
        BY_STATUS: 'By status',
        FROM: 'From',
        TO: 'To',
      },
      OPTIONS: {
        ALL: 'All',
        BUILT_IN: 'Built-in',
        CUSTOM: 'Custom',
        ACTIVE: 'Active',
        INACTIVE: 'Inactive',
      },
    },
    TOOLBAR: {
      SEARCH: {
        PLACEHOLDER: 'Search groups',
        BUTTON_LABEL: 'Search',
      },
      MANAGE: {
        BUTTON_LABEL: 'Manage',
      },
      COUNT_SUFFIX: { one: 'group', other: 'groups' },
      MORE: 'More',
      BULK: {
        SELECT: 'Bulk',
        EXIT: 'Exit bulk',
      },
    },
    EMPTY: {
      NO_GROUPS_FOUND: 'No Groups Found',
    },
    PAGINATION: {
      SHOW_ROWS: 'Show rows',
    },
    MODAL: {
      CANCEL: 'Cancel',
    },
  },
  KEYS: {
    NAME: 'name',
    DESCRIPTION: 'description',
    CATEGORY: 'categoryRef',
    CREATED_AT: 'creationDate',
    LAST_UPDATE: 'lastUpdateDate',
    CREATED_BY: 'createdBy',
    LAST_UPDATED_BY: 'lastUpdatedBy',
    MEMBERS: 'userRefs',
    ACTIONS: 'actions',
    MORE_MENU_BULK: 'bulk',
    FILTER_CATEGORY: 'category',
    FILTER_CATEGORY_ALL: 'all',
  } as const,
  SIZES: {
    COLUMNS: {
      NAME: 150,
      DESCRIPTION: 150,
      CATEGORY: 130,
      // Header label + icon + sort measured at ~158/157/180px; narrower wraps them.
      CREATED: 160,
      LAST_UPDATE: 160,
      CREATED_BY: 140,
      LAST_UPDATED_BY: 180,
      // Its header label, icon and sort (measured).
      MEMBERS: 124,
      // Two row buttons with their gap, plus the cell padding (measured).
      ACTIONS: 80,
    },
    // Measured natural widths of the toolbar row: ~448px by default and ~604px in
    // bulk mode. Below these the controls fall back to icons.
    TOOLBAR_COMPACT_WIDTH: {
      DEFAULT: 500,
      BULK: 660,
    },
  },
  ERROR_MESSAGES: {
    CLIENT: {
      FETCH_GROUPS_FAILED: '[APIClient] Failed to fetch groups:',
      FETCH_GROUP_DETAILS_FAILED: (id: string) =>
        `[APIClient] Failed to fetch group details for ${id}:`,
      CREATE_GROUP_FAILED: (name: string) => `[APIClient] Failed to create group: ${name}`,
      UPDATE_GROUP_FAILED: (id: string) => `[APIClient] Failed to update group: ${id}`,
      DELETE_GROUP_FAILED: (id: string) => `[APIClient] Failed to delete group: ${id}`,
      DELETE_GROUP_MISSING_ID: '[APIClient] Cannot delete group: missing id',
    },
  },
} as const;

export const GROUPS_ERROR_MESSAGES = GROUPS_CONSTANTS.ERROR_MESSAGES;
