import { describe, expect, it } from 'vitest';
import { createEntityReducers } from './entityReducers';

interface Item {
  id: string;
  name: string;
}

interface ItemsState {
  items: Item[];
  details: Item | null;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  deletingIds: string[];
}

const reducers = createEntityReducers<Item, ItemsState>(
  (state) => state.items,
  (state, items) => {
    state.items = items;
  },
);

const a = { id: 'a', name: 'alpha' };
const b = { id: 'b', name: 'beta' };

const stateWith = (overrides: Partial<ItemsState> = {}): ItemsState => ({
  items: [a, b],
  details: null,
  loading: false,
  loaded: false,
  error: null,
  deletingIds: [],
  ...overrides,
});

const payload = <P>(value: P) => ({ type: 'test', payload: value });
const withArg = (arg: string) => ({ type: 'test', payload: undefined, meta: { arg } });

describe('createEntityReducers', () => {
  it('marks a fetch pending, then stores the list and keeps only live deleting ids', () => {
    const state = stateWith({ error: 'old', deletingIds: ['a', 'gone'] });
    reducers.fetchPending(state);
    expect(state).toMatchObject({ loading: true, error: null });

    const fresh = { id: 'a', name: 'renamed' };
    reducers.fetchFulfilled(state, payload([fresh]));
    expect(state).toMatchObject({
      loading: false,
      loaded: true,
      items: [fresh],
      deletingIds: ['a'],
    });
  });

  it.each([
    ['fetchRejected', reducers.fetchRejected],
    ['detailsRejected', reducers.detailsRejected],
  ])('%s stops loading and keeps the error', (_name, reject) => {
    const state = stateWith({ loading: true });
    reject(state, payload('boom'));
    expect(state).toMatchObject({ loading: false, error: 'boom' });
  });

  it('loads details and replaces the listed copy, leaving the list alone for an unlisted one', () => {
    const state = stateWith({ details: a, error: 'old' });
    reducers.detailsPending(state);
    expect(state).toMatchObject({ loading: true, details: null, error: null });

    const updated = { id: 'b', name: 'beta 2' };
    reducers.detailsFulfilled(state, payload(updated));
    expect(state).toMatchObject({ loading: false, details: updated, items: [a, updated] });

    reducers.detailsFulfilled(state, payload({ id: 'c', name: 'gamma' }));
    expect(state.items).toEqual([a, updated]);
  });

  it('adds a created item and selects it', () => {
    const state = stateWith({ error: 'old' });
    const created = { id: 'c', name: 'gamma' };
    reducers.createFulfilled(state, payload(created));
    expect(state).toMatchObject({ items: [a, b, created], details: created, error: null });
  });

  it('updates the listed item, and the details only when they show it', () => {
    const state = stateWith({ details: b, error: 'old' });
    const updated = { id: 'a', name: 'alpha 2' };
    reducers.updateFulfilled(state, payload(updated));
    expect(state).toMatchObject({ items: [updated, b], details: b, error: null });

    const shown = { id: 'b', name: 'beta 2' };
    reducers.updateFulfilled(state, payload(shown));
    expect(state.details).toEqual(shown);
  });

  it('tracks a delete once, and clears it on failure', () => {
    const state = stateWith();
    reducers.deletePending(state, withArg('a'));
    reducers.deletePending(state, withArg('a'));
    reducers.deletePending(state, withArg(''));
    expect(state.deletingIds).toEqual(['a']);

    reducers.deleteRejected(state, withArg('a'));
    expect(state.deletingIds).toEqual([]);
  });

  it('removes a deleted item and drops its details only when they show it', () => {
    const state = stateWith({ details: b, deletingIds: ['a', 'b'], error: 'old' });
    reducers.deleteFulfilled(state, payload('a'));
    expect(state).toMatchObject({ items: [b], details: b, deletingIds: ['b'], error: null });

    reducers.deleteFulfilled(state, payload('b'));
    expect(state).toMatchObject({ items: [], details: null, deletingIds: [] });
  });
});
