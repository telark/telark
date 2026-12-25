import { act } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderAppHook } from '../../../../test';
import { GROUPS_CONSTANTS } from '../../groups/constants';
import { useBulkDelete } from './useBulkDelete';

describe('useBulkDelete', () => {
  it('deletes nothing and keeps the selection when fewer than two are selected', async () => {
    const deleteOne = vi.fn();
    const setSelected = vi.fn();
    const { result } = renderAppHook(() =>
      useBulkDelete({
        selected: ['only'],
        setSelected,
        deleteOne,
        texts: GROUPS_CONSTANTS.LABELS.ACTIONS,
      }),
    );

    await act(() => result.current.handleBulkDelete());

    expect(deleteOne).not.toHaveBeenCalled();
    expect(setSelected).not.toHaveBeenCalled();
    expect(result.current.isDeleting).toBe(false);
  });
});
