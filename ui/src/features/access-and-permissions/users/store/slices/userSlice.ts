import { createSlice } from '@reduxjs/toolkit';
import type { User, UsersState } from '../../models';
import {
  fetchAllUsersThunk,
  fetchAllUsersSilentThunk,
  fetchUserDetailsThunk,
} from '../thunks/fetchThunks';
import { createUserThunk, updateUserThunk, deleteUserThunk } from '../thunks/mutationThunks';
import { createEntityReducers } from '../../../shared/store/entityReducers';

export {
  fetchAllUsersThunk,
  fetchAllUsersSilentThunk,
  fetchUserDetailsThunk,
} from '../thunks/fetchThunks';

export { createUserThunk, updateUserThunk, deleteUserThunk } from '../thunks/mutationThunks';

const reducers = createEntityReducers<User, UsersState>(
  (state) => state.users,
  (state, items) => {
    state.users = items;
  },
);

const initialState: UsersState = {
  users: [],
  details: null,
  loading: false,
  loaded: false,
  error: null,
  deletingIds: [],
};

const userSlice = createSlice({
  name: 'users',
  initialState,
  reducers: {
    clearDetails(state) {
      state.details = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllUsersThunk.pending, reducers.fetchPending)
      .addCase(fetchAllUsersThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchAllUsersThunk.rejected, reducers.fetchRejected)
      .addCase(fetchAllUsersSilentThunk.fulfilled, reducers.fetchFulfilled)
      .addCase(fetchUserDetailsThunk.pending, reducers.detailsPending)
      .addCase(fetchUserDetailsThunk.fulfilled, reducers.detailsFulfilled)
      .addCase(fetchUserDetailsThunk.rejected, reducers.detailsRejected)
      .addCase(createUserThunk.fulfilled, reducers.createFulfilled)
      .addCase(updateUserThunk.fulfilled, reducers.updateFulfilled)
      .addCase(deleteUserThunk.pending, reducers.deletePending)
      .addCase(deleteUserThunk.fulfilled, reducers.deleteFulfilled)
      .addCase(deleteUserThunk.rejected, reducers.deleteRejected);
  },
});

export const { clearDetails } = userSlice.actions;

export default userSlice.reducer;
