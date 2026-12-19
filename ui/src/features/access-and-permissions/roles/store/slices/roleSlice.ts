import { createSlice } from '@reduxjs/toolkit';
import type { Role, RolesState } from '../../models';
import {
  fetchAllRolesThunk,
  fetchAllRolesSilentThunk,
  fetchRoleDetailsThunk,
} from '../thunks/fetchThunks';
import { createRoleThunk, updateRoleThunk, deleteRoleThunk } from '../thunks/mutationThunks';
import { createEntityReducers } from '../../../shared/store/entityReducers';

const reducers = createEntityReducers<Role, RolesState>(
  (state) => state.roles,
  (state, items) => {
    state.roles = items;
  },
);

const initialState: RolesState = {
  roles: [],
  details: null,
  loading: false,
  loaded: false,
  error: null,
  deletingIds: [],
};

const roleSlice = createSlice({
  name: 'roles',
  initialState,
  reducers: {
    clearRoleDetails: (state) => {
      state.details = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllRolesThunk.pending, reducers.fetchPending)
      .addCase(fetchAllRolesThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchAllRolesThunk.rejected, reducers.fetchRejected)
      .addCase(fetchAllRolesSilentThunk.pending, reducers.fetchPending)
      .addCase(fetchAllRolesSilentThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchAllRolesSilentThunk.rejected, reducers.fetchRejected)
      .addCase(fetchRoleDetailsThunk.pending, reducers.detailsPending)
      .addCase(fetchRoleDetailsThunk.fulfilled, reducers.detailsFulfilled)
      .addCase(fetchRoleDetailsThunk.rejected, reducers.detailsRejected)
      .addCase(createRoleThunk.fulfilled, reducers.createFulfilled)
      .addCase(updateRoleThunk.fulfilled, reducers.updateFulfilled)
      .addCase(deleteRoleThunk.pending, reducers.deletePending)
      .addCase(deleteRoleThunk.fulfilled, reducers.deleteFulfilled)
      .addCase(deleteRoleThunk.rejected, reducers.deleteRejected);
  },
});

export const { clearRoleDetails } = roleSlice.actions;
export default roleSlice.reducer;
