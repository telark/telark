import { COMMON_VALUES } from './common';

export const TIME_FORMATS = {
  DEFAULT: 'eee, d MMM yyyy',
  SHORT: 'MMM d, yyyy',
  DATE_TIME: 'MMM d, yyyy HH:mm',
  // A moment this year, to compare at a glance: "Oct 20, 19:45".
  SHORT_DATE_TIME: 'MMM d, HH:mm',
  // The end of a range on its start's day: "Oct 22, 08:00 → 20:00".
  HOUR_MINUTE: 'HH:mm',
  DAY_HEADER: 'MMMM d, yyyy',
  DATE_KEY: 'yyyy-MM-dd',
} as const;

export const TIME_ZONE = {
  FALLBACK: 'UTC',
  PARTS_LOCALE: 'en-US',
  HOUR_CYCLE: 'h23',
  OFFSET_NAME: 'longOffset',
  // Intl writes GMT+02:00, or a bare GMT at zero offset: labels read UTC+02:00 and UTC+00:00.
  INTL_OFFSET_PREFIX: 'GMT',
  OFFSET_PREFIX: 'UTC',
  ZERO_OFFSET_LABEL: 'UTC+00:00',
} as const;

export const TIME_CONFIGS = {
  UPDATE_INTERVAL: 60000, // 1 minute in milliseconds
  MS_PER_SECOND: 1000,
} as const;
// A synchronous revoke can cancel a download in Firefox and Safari, so it waits this long.
export const OBJECT_URL_REVOKE_DELAY_MS = 1_000;

export const TIME_TEXTS = {
  INVALID_DATE: COMMON_VALUES.DATES.INVALID,
  JUST_NOW: 'just now',
  AGO_SHORT: (count: number, unit: string) => `${count}${unit} ago`,
  // Between a date and its age: "Oct 20, 19:45 · 1d ago".
  DATE_AGE_SEPARATOR: '·',
} as const;

// Compact relative time ("5h ago"), largest unit first, as [suffix, seconds].
export const TIME_AGO_SHORT_UNITS: readonly (readonly [string, number])[] = [
  ['y', 31536000],
  ['mo', 2592000],
  ['d', 86400],
  ['h', 3600],
  ['m', 60],
];

export const TIME_REMAINING = {
  ENDED: 'Ended',
  UNIT_DAY: 'd',
  UNIT_HOUR: 'h',
  UNIT_MINUTE: 'm',
  UNIT_SECOND: 's',
  TICK_SLOW_MS: 30000,
  TICK_FAST_MS: 1000,
  FAST_THRESHOLD_SEC: 60,
} as const;
