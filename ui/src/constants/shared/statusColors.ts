import { DEFAULT_COLORS } from './colors';

const {
  SUCCESS,
  DANGER,
  WARNING,
  NEUTRAL,
  SUCCESS_TEXT,
  NEUTRAL_TEXT,
  TEXT_SECONDARY,
  TEXT_MUTED,
  ICON_MUTED,
  ICON_SECONDARY,
} = DEFAULT_COLORS;

// Every status → color mapping in one place. Values are DEFAULT_COLORS accents (dots,
// tints, charts); `getPillColor` turns one into its pill color. `undefined` means the
// neutral pill.
export const STATUS_COLORS = {
  PLAN_PHASE: {
    active: SUCCESS,
    scheduled: NEUTRAL,
    failed: DANGER,
    terminated: NEUTRAL,
    canceled: NEUTRAL,
    draft: NEUTRAL,
    pending_approval: WARNING,
  },
  // The phases plan cards draw as outlines, like the Upcoming protection badge on application cards.
  PLAN_PHASE_OUTLINE: {
    scheduled: TEXT_MUTED,
    terminated: TEXT_MUTED,
    canceled: TEXT_MUTED,
  } as Readonly<Record<string, string | undefined>>,
  PLAN_HEALTH: {
    unknown: NEUTRAL,
    healthy: SUCCESS,
    drifted: WARNING,
    degraded: WARNING,
    // No policy engine: the plan records but cannot enforce, which is informational, not a fault.
    recording_only: NEUTRAL,
  },
  // An audit plan only records what it would refuse, so it stays neutral: red is a refusal.
  PLAN_MODE: {
    audit: NEUTRAL,
    enforce: DANGER,
  },
  VIOLATION_RESULT: {
    pass: SUCCESS,
    fail: DANGER,
    warn: WARNING,
    error: DANGER,
    skip: NEUTRAL,
  },
  // What wrote the report, not how the plan went, so every trigger is the neutral pill.
  PLAN_REPORT_TRIGGER: {
    end: undefined,
    cancel: undefined,
    manual: undefined,
    window: undefined,
  },
  APPLICATION_HEALTH: {
    healthy: SUCCESS,
    degraded: WARNING,
    down: DANGER,
  } as Readonly<Record<string, string>>,
  // App History dots: only incidents and recoveries carry a status.
  APPLICATION_CHANGE: {
    incident: DANGER,
    recovery: SUCCESS,
    other: NEUTRAL,
  },
  // The one colored chip on a History entry, never blue. Low has no key: the neutral pill.
  APPLICATION_CHANGE_SEVERITY: {
    critical: DANGER,
    high: DANGER,
    medium: WARNING,
  } as Readonly<Record<string, string>>,
  // Unprotected is the risk, the one filled pill. The rest are outlines in these colors: the
  // nominal Protected in green, auditing and pending in two neutral tones.
  APPLICATION_COVERAGE: {
    enforcing: SUCCESS_TEXT,
    auditing: TEXT_SECONDARY,
    upcoming: TEXT_MUTED,
    // Neutral, like auditing: the warning icon alone marks it (user, 2026-10-22).
    none: TEXT_SECONDARY,
  },
  ROLLBACK: {
    success: SUCCESS,
    failed: DANGER,
    inProgress: NEUTRAL,
    pending: WARNING,
    aborted: undefined,
    unknown: undefined,
  },
  SNAPSHOT_DIFF: {
    add: SUCCESS,
    remove: DANGER,
    change: WARNING,
  },
  USER_STATE: {
    active: SUCCESS,
    suspended: DANGER,
  } as Readonly<Record<string, string>>,
  // A pending auth request waits on the bootstrap account, so it is the one that asks for attention.
  BOOTSTRAP_REQUEST: {
    pending: WARNING,
    approved: SUCCESS,
    canceled: undefined,
    completed: SUCCESS,
  } as Readonly<Record<string, string | undefined>>,
  INSIGHT_SEVERITY: {
    critical: DANGER,
    warning: WARNING,
    info: TEXT_MUTED,
  },
  // No accent is the neutral pill: Info wears the same one as the category tag.
  INSIGHT_SEVERITY_PILL: { critical: DANGER, warning: WARNING, info: undefined },
  INSIGHT_TRIAGE: { acknowledged: SUCCESS, dismissed: undefined },
  ANALYZER_RUNTIME: {
    ready: SUCCESS,
    unreachable: DANGER,
    absent: WARNING,
    model_missing: WARNING,
    unsupported: WARNING,
    pulling: NEUTRAL,
  },
  // A local image ID wears the neutral pill. Any version behind the newest is drift (amber).
  IMAGE_MARKER: {
    tagMoved: WARNING,
    running: SUCCESS,
    local: undefined,
    trailing: WARNING,
  },
  // Text with a dot, never red or amber: those, and the gray pill, mean severity.
  INSIGHT_STATE: {
    open: NEUTRAL_TEXT,
    updated: NEUTRAL_TEXT,
    stale: TEXT_MUTED,
    resolved: SUCCESS_TEXT,
  },
  NOTIFICATION_SEVERITY: {
    info: NEUTRAL,
    success: SUCCESS,
    warning: WARNING,
    error: DANGER,
  } as Readonly<Record<string, string>>,
  // History's map (APPLICATION_CHANGE_SEVERITY); the chart dashes the high line apart from critical.
  HOME_SEVERITY: {
    critical: DANGER,
    high: DANGER,
    medium: WARNING,
    low: ICON_SECONDARY,
    other: ICON_MUTED,
  },
  HOME_PLAN_EVENT: {
    created: NEUTRAL,
    started: SUCCESS,
    terminated: ICON_SECONDARY,
  },
} as const;
