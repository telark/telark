import { createSlice } from '@reduxjs/toolkit';
import type { Group, GroupsState } from '../../models';
import {
  fetchAllGroupsThunk,
  fetchAllGroupsSilentThunk,
  fetchGroupDetailsThunk,
} from '../thunks/fetchThunks';
import { createGroupThunk, updateGroupThunk, deleteGroupThunk } from '../thunks/mutationThunks';
import { createEntityReducers } from '../../../shared/store/entityReducers';

const reducers = createEntityReducers<Group, GroupsState>(
  (state) => state.groups,
  (state, items) => {
    state.groups = items;
  },
);

const initialState: GroupsState = {
  groups: [],
  details: null,
  loading: false,
  loaded: false,
  error: null,
  deletingIds: [],
};

const groupSlice = createSlice({
  name: 'groups',
  initialState,
  reducers: {
    clearGroupDetails: (state) => {
      state.details = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllGroupsThunk.pending, reducers.fetchPending)
      .addCase(fetchAllGroupsThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchAllGroupsThunk.rejected, reducers.fetchRejected)
      .addCase(fetchAllGroupsSilentThunk.pending, reducers.fetchPending)
      .addCase(fetchAllGroupsSilentThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchAllGroupsSilentThunk.rejected, reducers.fetchRejected)
      .addCase(fetchGroupDetailsThunk.pending, reducers.detailsPending)
      .addCase(fetchGroupDetailsThunk.fulfilled, reducers.detailsFulfilled)
      .addCase(fetchGroupDetailsThunk.rejected, reducers.detailsRejected)
      .addCase(createGroupThunk.fulfilled, reducers.createFulfilled)
      .addCase(updateGroupThunk.fulfilled, reducers.updateFulfilled)
      .addCase(deleteGroupThunk.pending, reducers.deletePending)
      .addCase(deleteGroupThunk.fulfilled, reducers.deleteFulfilled)
      .addCase(deleteGroupThunk.rejected, reducers.deleteRejected);
  },
});

export const { clearGroupDetails } = groupSlice.actions;
export default groupSlice.reducer;
