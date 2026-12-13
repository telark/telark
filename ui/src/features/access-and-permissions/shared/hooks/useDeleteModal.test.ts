import { act } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderAppHook } from '../../../../test';
import { useDeleteModal } from './useDeleteModal';

describe('useDeleteModal', () => {
  it('deletes nothing once its record is gone, and stays open', async () => {
    const onConfirm = vi.fn();
    const { result } = renderAppHook(() => useDeleteModal<string>(null, { onConfirm }));

    act(() => result.current.openDeleteModal());
    await act(() => result.current.handleConfirmDelete());

    expect(onConfirm).not.toHaveBeenCalled();
    expect(result.current.deleteModalOpen).toBe(true);
  });
});
