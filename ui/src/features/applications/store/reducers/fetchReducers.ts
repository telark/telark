import type { PayloadAction } from '@reduxjs/toolkit';
import type { Application, ApplicationsState, SnapshotManifestState } from '../../models';
import { SNAPSHOT_MANIFEST_CACHE_LIMIT } from '../../constants';
import { STORE_ERRORS } from '../../../../constants/store/store';
import { keepUnchanged } from '../../../../store/keepUnchanged';

// Re-inserting the key on every open moves it to the end of the object's key
// order, which is what lets "oldest key" == "least recently opened" below.
function setSnapshotManifestEntry(
  state: ApplicationsState,
  manifestKey: string,
  entry: SnapshotManifestState,
): void {
  delete state.snapshotManifests[manifestKey];
  state.snapshotManifests[manifestKey] = entry;
  const keys = Object.keys(state.snapshotManifests);
  for (let i = 0; i < keys.length - SNAPSHOT_MANIFEST_CACHE_LIMIT; i += 1) {
    delete state.snapshotManifests[keys[i]];
  }
}

export const handleFetchApplicationsPending = (state: ApplicationsState) => {
  state.loading = true;
  state.error = null;
};

export const handleFetchApplicationsFulfilled = (
  state: ApplicationsState,
  action: PayloadAction<Application[]>,
) => {
  state.loading = false;
  state.loaded = true;
  state.applications = keepUnchanged(state.applications, action.payload, (app) => app.name);
  state.error = null;
};

export const handleFetchApplicationsRejected = (
  state: ApplicationsState,
  action: PayloadAction<unknown>,
) => {
  state.loading = false;
  state.error = String(action.payload || STORE_ERRORS.FETCH_APPLICATIONS);
};

export const handleFetchApplicationsSilentRejected = (
  state: ApplicationsState,
  action: PayloadAction<unknown>,
) => {
  if (!state.applications || state.applications.length === 0) {
    state.error = String(action.payload || STORE_ERRORS.FETCH_APPLICATIONS);
  }
};

export const handleFetchApplicationDetailsPending = (state: ApplicationsState) => {
  // Only the first load (or a genuine navigation, which clears details first) shows
  // the full-page skeleton. A same-app refetch (poll interval, post-rollback
  // refresh) must not flip this, or the page unmounts and closes any open panel.
  if (!state.details) {
    state.loading = true;
  }
  state.error = null;
};

export const handleFetchApplicationDetailsFulfilled = (
  state: ApplicationsState,
  action: PayloadAction<Application>,
) => {
  state.loading = false;
  state.details = action.payload;
  state.error = null;
};

export const handleFetchApplicationDetailsRejected = (
  state: ApplicationsState,
  action: PayloadAction<unknown>,
) => {
  state.loading = false;
  state.error = String(action.payload || STORE_ERRORS.FETCH_APPLICATION_DETAILS);
};

export const handleUpdateApplicationFulfilled = (
  state: ApplicationsState,
  action: PayloadAction<Application>,
) => {
  const updated = action.payload;
  const idx = state.applications.findIndex((a) => a.name === updated.name);
  if (idx >= 0) {
    state.applications[idx] = updated;
  }
  if (state.details?.name === updated.name) {
    state.details = updated;
  }
  state.error = null;
};

export const handleResetApplicationFulfilled = (
  state: ApplicationsState,
  action: PayloadAction<string>,
) => {
  const name = action.payload;
  state.applications = state.applications.filter((a) => a.name !== name);
  if (state.details?.name === name) {
    state.details = null;
  }
  state.error = null;
};

export const handleFetchSnapshotManifestPending = (
  state: ApplicationsState,
  action: { meta: { arg: { manifestKey: string } } },
) => {
  const { manifestKey } = action.meta.arg;
  setSnapshotManifestEntry(state, manifestKey, { loading: true, error: null, data: null });
};

export const handleFetchSnapshotManifestFulfilled = (
  state: ApplicationsState,
  action: PayloadAction<{ manifestKey: string; data: unknown }>,
) => {
  const { manifestKey, data } = action.payload;
  setSnapshotManifestEntry(state, manifestKey, { loading: false, error: null, data });
};

export const handleFetchSnapshotManifestRejected = (
  state: ApplicationsState,
  action: PayloadAction<unknown, string, { arg: { manifestKey: string } }>,
) => {
  const { manifestKey } = action.meta.arg;
  setSnapshotManifestEntry(state, manifestKey, {
    loading: false,
    error: String(action.payload || ''),
    data: null,
  });
};
