import type { PayloadAction } from '@reduxjs/toolkit';
import { keepUnchanged } from '../../../../store/keepUnchanged';

interface EntityState<T> {
  details: T | null;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  deletingIds: string[];
}

/** Case reducers shared by the groups, roles and users slices; `getList`/`setList` reach the entity list. */
export const createEntityReducers = <T extends { id: string }, S extends EntityState<T>>(
  getList: (state: S) => T[],
  setList: (state: S, items: T[]) => void,
) => {
  const rejected = (state: S, action: PayloadAction<unknown>) => {
    state.loading = false;
    state.error = action.payload as string;
  };
  const replaceInList = (state: S, item: T) => {
    const list = getList(state);
    const index = list.findIndex((entry) => entry.id === item.id);
    if (index !== -1) {
      list[index] = item;
    }
  };
  const dropDeleting = (state: S, deletedId: string) => {
    state.deletingIds = state.deletingIds.filter((id) => id !== deletedId);
  };

  return {
    fetchPending: (state: S) => {
      state.loading = true;
      state.error = null;
    },
    fetchFulfilled: (state: S, action: PayloadAction<T[]>) => {
      state.loading = false;
      state.loaded = true;
      setList(
        state,
        keepUnchanged(getList(state), action.payload, (item) => item.id),
      );
      state.error = null;
      const liveIds = new Set(action.payload.map((item) => item.id));
      state.deletingIds = state.deletingIds.filter((id) => liveIds.has(id));
    },
    fetchRejected: rejected,
    detailsPending: (state: S) => {
      state.loading = true;
      state.details = null;
      state.error = null;
    },
    detailsFulfilled: (state: S, action: PayloadAction<T>) => {
      state.loading = false;
      state.details = action.payload;
      replaceInList(state, action.payload);
    },
    detailsRejected: rejected,
    createFulfilled: (state: S, action: PayloadAction<T>) => {
      getList(state).push(action.payload);
      state.details = action.payload;
      state.error = null;
    },
    updateFulfilled: (state: S, action: PayloadAction<T>) => {
      replaceInList(state, action.payload);
      if (state.details?.id === action.payload.id) {
        state.details = action.payload;
      }
      state.error = null;
    },
    deletePending: (state: S, action: { meta: { arg: string } }) => {
      const id = action.meta.arg;
      if (id && !state.deletingIds.includes(id)) {
        state.deletingIds.push(id);
      }
    },
    deleteFulfilled: (state: S, action: PayloadAction<string>) => {
      setList(
        state,
        getList(state).filter((item) => item.id !== action.payload),
      );
      dropDeleting(state, action.payload);
      if (state.details?.id === action.payload) {
        state.details = null;
      }
      state.error = null;
    },
    deleteRejected: (state: S, action: PayloadAction<unknown, string, { arg: string }>) => {
      dropDeleting(state, action.meta.arg);
    },
  };
};
