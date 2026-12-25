import { APPLICATION_TRACKING_ANNOTATION_PREFIX } from '../../../constants/applications';
import type { ApplicationChangeLogEntry } from '../../../models';

// The tracking annotations the policy engine stamps on every write are the
// source of "last modified"; as change rows they are noise.
export const visibleChanges = (entry: ApplicationChangeLogEntry) =>
  (entry.changes ?? []).filter((c) => !c.field.includes(APPLICATION_TRACKING_ANNOTATION_PREFIX));

export const hasText = (value?: string | null) => value != null && String(value).length > 0;
