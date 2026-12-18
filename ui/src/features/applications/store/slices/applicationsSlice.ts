import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { ApplicationHealthQuickFilter, ApplicationsState } from '../../models';
import {
  fetchAllApplicationsThunk,
  fetchAllApplicationsSilentThunk,
  fetchApplicationDetailsThunk,
  fetchApplicationSnapshotsThunk,
  fetchSnapshotManifestThunk,
  updateApplicationThunk,
  resetApplicationThunk,
  triggerApplicationRollbackThunk,
  abortApplicationRollbackThunk,
} from '../thunks/fetchThunks';
import {
  handleFetchApplicationsPending,
  handleFetchApplicationsFulfilled,
  handleFetchApplicationsRejected,
  handleFetchApplicationsSilentRejected,
  handleFetchApplicationDetailsPending,
  handleFetchApplicationDetailsFulfilled,
  handleFetchApplicationDetailsRejected,
  handleFetchSnapshotManifestPending,
  handleFetchSnapshotManifestFulfilled,
  handleFetchSnapshotManifestRejected,
  handleUpdateApplicationFulfilled,
  handleResetApplicationFulfilled,
} from '../reducers/fetchReducers';

export {
  fetchAllApplicationsThunk,
  fetchAllApplicationsSilentThunk,
  fetchApplicationDetailsThunk,
  fetchApplicationSnapshotsThunk,
  fetchSnapshotManifestThunk,
  updateApplicationThunk,
  resetApplicationThunk,
  triggerApplicationRollbackThunk,
  abortApplicationRollbackThunk,
} from '../thunks/fetchThunks';

const initialState: ApplicationsState = {
  applications: [],
  details: null,
  loading: false,
  loaded: false,
  error: null,
  snapshots: [],
  snapshotsLoading: false,
  snapshotsError: null,
  snapshotManifests: {},
  searchValue: '',
  currentPage: 1,
  appliedFilters: {},
  bulkMode: false,
  selectedNames: [],
  healthQuickFilter: 'all',
};

const applicationsSlice = createSlice({
  name: 'applications',
  initialState,
  reducers: {
    clearDetails(state) {
      state.details = null;
    },
    setSearchValue: (state, action: PayloadAction<string>) => {
      state.searchValue = action.payload;
      state.currentPage = 1;
    },
    setCurrentPage: (state, action: PayloadAction<number>) => {
      state.currentPage = action.payload;
    },
    setAppliedFilters: (state, action: PayloadAction<Record<string, unknown>>) => {
      state.appliedFilters = action.payload;
      state.currentPage = 1;
    },
    clearAllFilters: (state) => {
      state.appliedFilters = {};
      state.currentPage = 1;
    },
    removeFilterValue: (
      state,
      action: PayloadAction<{ key: string; value?: string; clearAll?: boolean }>,
    ) => {
      const { key, value, clearAll } = action.payload;
      if (clearAll) {
        state.appliedFilters = {};
        state.currentPage = 1;
        return;
      }
      const current = state.appliedFilters[key];
      if (Array.isArray(current)) {
        state.appliedFilters[key] = current.filter((item) => String(item) !== String(value));
      } else if (current && typeof current === 'object' && key === 'dateRange') {
        state.appliedFilters[key] = {};
      } else {
        delete state.appliedFilters[key];
      }
      state.currentPage = 1;
    },
    setBulkMode: (state, action: PayloadAction<boolean>) => {
      state.bulkMode = action.payload;
    },
    setSelectedNames: (state, action: PayloadAction<string[]>) => {
      state.selectedNames = action.payload || [];
    },
    toggleSelectedName: (state, action: PayloadAction<{ name: string; checked: boolean }>) => {
      const { name, checked } = action.payload;
      if (!name) return;
      const current = new Set(state.selectedNames || []);
      if (checked) {
        current.add(name);
      } else {
        current.delete(name);
      }
      state.selectedNames = Array.from(current);
    },
    setHealthQuickFilter: (state, action: PayloadAction<ApplicationHealthQuickFilter>) => {
      state.healthQuickFilter = action.payload;
      state.currentPage = 1;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllApplicationsThunk.pending, handleFetchApplicationsPending)
      .addCase(fetchAllApplicationsThunk.fulfilled, handleFetchApplicationsFulfilled)
      .addCase(fetchAllApplicationsThunk.rejected, handleFetchApplicationsRejected)
      .addCase(fetchAllApplicationsSilentThunk.fulfilled, handleFetchApplicationsFulfilled)
      .addCase(fetchAllApplicationsSilentThunk.rejected, handleFetchApplicationsSilentRejected)
      .addCase(fetchApplicationDetailsThunk.pending, handleFetchApplicationDetailsPending)
      .addCase(fetchApplicationDetailsThunk.fulfilled, handleFetchApplicationDetailsFulfilled)
      .addCase(fetchApplicationDetailsThunk.rejected, handleFetchApplicationDetailsRejected)
      .addCase(fetchApplicationSnapshotsThunk.pending, (state) => {
        state.snapshotsLoading = true;
        state.snapshotsError = null;
      })
      .addCase(fetchApplicationSnapshotsThunk.fulfilled, (state, action) => {
        state.snapshotsLoading = false;
        state.snapshots = action.payload;
        state.snapshotsError = null;
      })
      .addCase(fetchApplicationSnapshotsThunk.rejected, (state, action) => {
        state.snapshotsLoading = false;
        state.snapshotsError = String(action.payload || '');
      })
      .addCase(fetchSnapshotManifestThunk.pending, handleFetchSnapshotManifestPending)
      .addCase(fetchSnapshotManifestThunk.fulfilled, handleFetchSnapshotManifestFulfilled)
      .addCase(fetchSnapshotManifestThunk.rejected, handleFetchSnapshotManifestRejected)
      .addCase(updateApplicationThunk.fulfilled, handleUpdateApplicationFulfilled)
      .addCase(resetApplicationThunk.fulfilled, handleResetApplicationFulfilled)
      .addCase(triggerApplicationRollbackThunk.fulfilled, handleUpdateApplicationFulfilled)
      .addCase(abortApplicationRollbackThunk.fulfilled, handleUpdateApplicationFulfilled);
  },
});

export const {
  clearDetails,
  setSearchValue,
  setCurrentPage,
  setAppliedFilters,
  clearAllFilters,
  removeFilterValue,
  setBulkMode,
  setSelectedNames,
  toggleSelectedName,
  setHealthQuickFilter,
} = applicationsSlice.actions;
export default applicationsSlice.reducer;
