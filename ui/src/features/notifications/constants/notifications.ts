// The fallback while the live stream is down: connecting, backing off, or an exporter without it.
export const NOTIFICATIONS_POLL_INTERVAL_MS = 30000;
export const NOTIFICATIONS_STREAM_CHANGED = 'changed';
export const NOTIFICATIONS_CACHE_KEY = 'telark:notifications:cache';
export const NOTIFICATIONS_CACHE_MAX_ITEMS = 200;
export const NOTIFICATIONS_PANEL_WIDTH = 420;

export const NOTIFICATION_TYPES = {
  ROLLBACK_COMPLETED: 'rollback.completed',
  ROLE_CHANGED: 'role.changed',
  GROUP_MEMBERSHIP_CHANGED: 'group.membership.changed',
  PLAN_APPROVAL_REQUESTED: 'plan.approval.requested',
  PLAN_APPROVAL_DECIDED: 'plan.approval.decided',
  ENROLL_LINK_CREATED: 'enroll.link.created',
  ENROLL_LINK_USED: 'enroll.link.used',
  INCIDENT_CRITICAL: 'incident.critical',
  BOOTSTRAP_REQUEST: 'bootstrap.request',
} as const;

export const NOTIFICATIONS_STORE_ACTIONS = {
  FETCH: 'notifications/fetch',
  MARK_READ: 'notifications/markRead',
  MARK_ALL_READ: 'notifications/markAllRead',
  CLEAR: 'notifications/clear',
  DELETE: 'notifications/delete',
} as const;

export const NOTIFICATIONS_TEXTS = {
  TITLE: 'Notifications',
  EMPTY_TITLE: 'No notifications yet',
  EMPTY_DESCRIPTION: "You're all caught up. New activity will show up here.",
  MARK_ALL_READ: 'Mark all read',
  CLEAR_ALL: 'Clear all',
  MARK_READ: 'Mark as read',
  DELETE: 'Delete',
  // An unread row's name: the dot that shows it is decoration.
  UNREAD_LABEL: (title: string) => `Unread, ${title}`,
  BELL_UNREAD_NOUN: 'unread notification',
} as const;
