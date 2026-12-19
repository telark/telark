import { act } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderAppHook } from '../../../../test';
import { useEntityListState } from './useEntityListState';

const ITEMS = [{ id: 'a' }, { id: 'b' }];

describe('useEntityListState', () => {
  it('clears the selection when bulk mode ends, and keeps it while bulk mode starts', () => {
    const { result } = renderAppHook(() => useEntityListState(ITEMS, []));

    act(() => result.current.setSelected(['a']));
    act(() => result.current.toggleBulkMode());
    expect(result.current).toMatchObject({ bulkMode: true, selected: ['a'] });

    act(() => result.current.toggleBulkMode());
    expect(result.current).toMatchObject({ bulkMode: false, selected: [], selectedCount: 0 });
  });
});
