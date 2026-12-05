import { pluralize } from '../../../../utils/helpers/format';

export const USERS_CONSTANTS = {
  LABELS: {
    HEADER_TITLE: 'Members',
    HEADER_SUBTITLE: 'Manage existing members',
    MESSAGES: {
      CREATED: (name: string) => `User "${name}" created`,
      UPDATED: (name: string) => `User "${name}" updated`,
      DELETED: (name: string) => `User "${name}" deleted`,
      ROLE_ASSIGNED: (userName: string) => `Role assigned to "${userName}"`,
      GROUP_ASSIGNED: (userName: string) => `Group assigned to "${userName}"`,
      CREATE_FAILED: 'Failed to create user',
      UPDATE_FAILED: 'Failed to update user',
      DELETE_FAILED: 'Failed to delete user',
      ROLE_ASSIGN_FAILED: 'Failed to assign role',
      GROUP_ASSIGN_FAILED: 'Failed to assign group',
      ROLE_DEASSIGNED: (roleName: string) => `Role "${roleName}" was removed`,
      ROLE_DEASSIGN_FAILED: 'Failed to remove role',
      GROUP_DEASSIGNED: (groupName: string) => `Group "${groupName}" was removed`,
      GROUP_DEASSIGN_FAILED: 'Failed to remove group',
      NO_ASSIGNED_GROUPS: 'No groups assigned yet',
      NO_USERS_TITLE: 'No members yet',
      NO_USERS_DESCRIPTION: 'Create your first member to get started.',
      ONLY_SELF_TITLE: 'No other members to show',
      ONLY_SELF_DESCRIPTION:
        'You can see only your own account. Ask an admin for access to other members.',
      NO_GROUPS_AVAILABLE: 'No groups available',
      NO_GROUP_ROLES: 'No roles inherited from groups',
      ROLE_INHERITED_FROM_GROUP: (groupNames: string) => `Inherited from ${groupNames}`,
      LOADING_ROLES: 'Loading roles...',
      LOADING_GROUPS: 'Loading groups...',
    },
    VALIDATION: {
      USERNAME_TAKEN: 'Username is already taken',
      USERNAME_INVALID_CHARS:
        'Username can only contain letters, numbers, hyphens (-), and underscores (_)',
      USERNAME_LENGTH: (min: number, max: number) =>
        `Username must be between ${min} and ${max} characters`,
      INVALID_EMAIL: 'Please enter a valid email address',
      EMAIL_TAKEN: 'Email is already used by another member',
      FULLNAME_SPECIAL_CHARS: 'Full name must not contain special characters',
    },
    COLUMNS: {
      USERNAME: 'Username',
      FULLNAME: 'Full Name',
      EMAIL: 'Email',
      ROLES: 'Roles',
      CREATED: 'Creation Date',
      NO_ROLES: 'No roles',
      ROLE_NOUN: 'role',
      GROUP_ROLES_NOT_COUNTED: "Roles from groups aren't counted because you can't view groups",
      STATE: 'State',
      INVITE: 'Invite',
    },
    BOOTSTRAP_PILL: {
      LABEL: 'Bootstrap',
      TOOLTIP: "Created by the chart. It can't be deleted or changed here.",
    },
    INVITE_PILL: {
      PENDING: 'Invite pending',
      EXPIRED: 'Invite expired',
      ENROLLED: 'Enrolled',
      NOT_INVITED: 'Not invited',
      NOT_INVITED_TOOLTIP: 'This member has no open enrollment link.',
      SIGNED_IN: 'Signed in',
      SIGNED_IN_AT: (when: string) => `Last sign-in ${when}`,
      EXPIRES_AT: (when: string) => `Expires ${when}`,
      EXPIRED_AT: (when: string) => `Expired ${when}`,
      ENROLLED_AT: (when: string) => `Enrolled ${when}`,
    },
    ENROLL_LINK: {
      MENU: 'Enrollment link',
      CREATE: 'Create enrollment link',
      REVOKE: 'Revoke enrollment link',
      MODAL_TITLE: 'Enrollment link created',
      MODAL_SEND_TO: 'Send this link to ',
      MODAL_EXPIRES: (when: string) =>
        `. It adds one passkey, expires on ${when}, and won't be shown again.`,
      REVOKE_ACTION: 'revoke',
      REVOKE_RESOURCE: 'the enrollment link for',
      REVOKE_CONFIRM: 'Revoke',
      REVOKE_NOTE: 'The link stops working. You can create a new one at any time.',
      REVOKED: 'Enrollment link revoked',
      CREATE_FAILED: 'Failed to create the enrollment link',
      REVOKE_FAILED: 'Failed to revoke the enrollment link',
      BLOCKED: {
        NO_PERMISSION: 'You do not have permission to manage enrollment links',
        SELF: 'Use Add on another device for your own account',
        ABOVE_CALLER: 'This member has more access than you have',
        SUSPENDED: 'Reactivate this member before creating a link',
        NO_INVITE: 'No enrollment link to revoke',
      },
      REFUSED: {
        NOT_FOUND: 'This member was not found',
        SUSPENDED: 'This member is suspended. Reactivate the account first.',
        DELETING: 'This member is being deleted',
        RECOVERY:
          'This member already has a passkey. Only the bootstrap account or an Admin on ALL can manage their enrollment link.',
      },
    },
    VIEW_LABELS: {
      USERNAME: 'Username',
      STATUS: 'Status',
      CREATION_DATE: 'Creation Date',
    },
    ACTIONS: {
      VIEW_ROLE: 'View role',
      VIEW_GROUP: 'View group',
      MANAGE_STATE: 'Manage account state',
      EDIT_DISABLED_TOOLTIP: 'You do not have permission to edit users',
      DELETE: 'Delete',
      DELETE_DISABLED_TOOLTIP: 'You do not have permission to delete users',
      MANAGE_ROLES_DISABLED_TOOLTIP: 'You do not have permission to manage roles',
      MANAGE_GROUPS_DISABLED_TOOLTIP: 'You do not have permission to manage groups',
      ASSIGN_ROLE_DISABLED_TOOLTIP: 'You do not have permission to assign roles',
      REMOVE_ROLE_DISABLED_TOOLTIP: 'You do not have permission to remove roles',
      ADD_TO_GROUP_DISABLED_TOOLTIP: 'You do not have permission to add members to groups',
      REMOVE_FROM_GROUP_DISABLED_TOOLTIP:
        'You do not have permission to remove members from groups',
      BOOTSTRAP_LOCKED_TOOLTIP: 'Managed by the chart',
      SELF_LOCKED_TOOLTIP: 'You cannot delete your own account',
      DELETE_MODAL_TITLE: 'Delete User',
      DELETE_MODAL_OK: 'Delete',
      DEASSIGN_ROLE_MODAL_TITLE: 'Remove Role',
      DEASSIGN_ROLE_MODAL_ACTION: 'Remove',
      DEASSIGN_ROLE_MODAL_CONFIRM: 'Remove',
      DEASSIGN_ROLE_RESOURCE_TYPE: 'role',
      DEASSIGN_GROUP_MODAL_TITLE: 'Remove Group',
      DEASSIGN_GROUP_MODAL_ACTION: 'Remove',
      DEASSIGN_GROUP_MODAL_CONFIRM: 'Remove',
      DEASSIGN_GROUP_RESOURCE_TYPE: 'group',
      BULK_DELETE: 'Bulk Delete',
      BULK_DELETE_DISABLED_TOOLTIP: 'You do not have permission to delete users',
      BULK_DELETE_MODAL_TITLE: 'Delete Users',
      BULK_DELETE_RESOURCE: (count: number) => pluralize(count, 'user'),
      BULK_DELETE_LOADING: (count: number) => `Deleting ${pluralize(count, 'user')}...`,
      BULK_DELETE_SUCCESS: (count: number) => `${pluralize(count, 'user')} deleted successfully`,
      BULK_DELETE_FAILED: 'Failed to delete some users',
    },
    FILTER: {
      LABELS: {
        BY_CREATION_DATE: 'By creation date',
        BY_STATUS: 'By status',
        FROM: 'From',
        TO: 'To',
      },
      STATUS_OPTIONS: {
        ALL: 'All',
        ACTIVE: 'Active',
        INACTIVE: 'Inactive',
      },
    },
    FORM: {
      FIELDS: {
        USERNAME_LABEL: 'Username',
        USERNAME_PLACEHOLDER: 'e.g. john.doe',
        EMAIL_LABEL: 'Email',
        EMAIL_PLACEHOLDER: 'e.g. test@example.com',
        ROLE_LABEL: 'Roles',
      },
    },
    PANELS: {
      VIEW: {
        TITLE: 'User Details',
        TABS: {
          ROLES: 'Roles',
          GROUPS: 'Groups',
        },
        ROLE_SOURCE_LABEL: 'Role source',
        DIRECT_ROLES_BUTTON: 'Direct',
        DIRECT_ROLES_TOOLTIP: 'View roles assigned to this user directly',
      },
      MANAGE_STATE: {
        TITLE: 'Manage account state',
        SUBMIT_BUTTON: 'Update state',
        FIELD_LABEL: 'Account state',
        OPTION_ACTIVE: 'Active',
        OPTION_SUSPENDED: 'Suspended',
      },
      CREATE: {
        TITLE: 'Create Member',
        SUBMIT_BUTTON: 'Create Member',
      },
      MANAGE_ROLE: {
        TITLE: 'Manage Roles',
        SUBMIT_BUTTON: 'Update roles',
        SEARCH_PLACEHOLDER: 'Search roles by name or description...',
        SHOW_ASSIGNED_BUTTON: 'Assigned',
        SHOW_ASSIGNED_TOOLTIP:
          'View roles assigned to this user, including those inherited from groups',
        FROM_GROUPS_BUTTON: 'From Groups',
        FROM_GROUPS_TOOLTIP: 'View roles this user inherits from their groups',
      },
      MANAGE_GROUP: {
        TITLE: 'Manage Groups',
        SUBMIT_BUTTON: 'Update groups',
        SEARCH_PLACEHOLDER: 'Search groups by name or description...',
        SHOW_ASSIGNED_BUTTON: 'Assigned',
        SHOW_ASSIGNED_TOOLTIP: 'View groups assigned to this user',
      },
    },
    TOOLBAR: {
      SEARCH: {
        PLACEHOLDER: 'Search users by name, email...',
        BUTTON_LABEL: 'Search',
      },
      CREATE: {
        BUTTON_LABEL: 'Create Member',
        DISABLED_TOOLTIP: 'You do not have permission to create members',
      },
      MANAGE: {
        BUTTON_LABEL: 'Manage',
        ITEMS: {
          MANAGE_ROLES: 'Manage Roles',
          MANAGE_GROUPS: 'Manage Groups',
        },
      },
      COUNT_SUFFIX: { one: 'member', other: 'members' },
      MORE: 'More',
      BULK: {
        SELECT: 'Bulk',
        EXIT: 'Exit bulk',
      },
    },
    EMPTY: {
      NO_USERS_FOUND: 'No Users Found',
    },
    PAGINATION: {
      SHOW_ROWS: 'Show rows',
    },
    MODAL: {
      CANCEL: 'Cancel',
    },
  },
  // Matches the server's fallback for a derived name with no letters.
  DEFAULTS: { FULLNAME: 'User' },
  KEYS: {
    USERNAME: 'username',
    FULLNAME: 'fullname',
    EMAIL: 'email',
    ROLES: 'roleRefs',
    CREATION_DATE: 'creationDate',
    STATE: 'state',
    INVITE: 'invite',
    ACTIONS: 'actions',
    ENROLL_LINK_CREATE: 'enroll-link-create',
    ENROLL_LINK_REVOKE: 'enroll-link-revoke',
    MORE_MENU_BULK: 'bulk',
    FILTER_STATUS: 'status',
    FILTER_STATUS_ALL: 'all',
  } as const,
  SIZES: {
    // Every column has a width, so the page can tell when they outgrow the table. The free-text
    // columns ellipsize at theirs, the others fit their header (label, icon and sort) or content.
    COLUMNS: {
      // Room for a short username beside the Bootstrap pill.
      USERNAME: 180,
      FULLNAME: 130,
      EMAIL: 140,
      ROLE: 120,
      // Narrower wraps the "Creation Date" header onto two lines.
      CREATED: 160,
      STATE: 120,
      INVITE: 140,
      // Three row buttons with their gaps, plus the cell padding (measured).
      ACTIONS: 116,
    },
    // Measured natural widths of the toolbar row: ~475px by default and ~628px in
    // bulk mode (selection count + actions). Below these the controls fall back to
    // icons instead of overflowing into a scroll.
    TOOLBAR_COMPACT_WIDTH: {
      DEFAULT: 530,
      BULK: 680,
    },
  },
} as const;
