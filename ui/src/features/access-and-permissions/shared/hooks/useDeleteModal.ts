import React, { useState, useCallback } from 'react';

export interface UseDeleteModalOptions<T> {
  /** Deletes the item and reports success; a throw keeps the modal open. */
  onConfirm: (item: T) => Promise<unknown>;
  /** Runs once the modal has closed, still inside the deleting state. */
  onDeleted?: (item: T) => Promise<unknown>;
  onError?: (error: unknown, item: T) => void;
}

export interface UseDeleteModalReturn {
  deleteModalOpen: boolean;
  isDeleting: boolean;
  openDeleteModal: () => void;
  closeDeleteModal: (e?: React.MouseEvent | React.KeyboardEvent) => void;
  handleConfirmDelete: () => Promise<void>;
}

export const useDeleteModal = <T>(
  item: T | null,
  { onConfirm, onDeleted, onError }: UseDeleteModalOptions<T>,
): UseDeleteModalReturn => {
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [isDeleting, setIsDeleting] = useState(false);

  const openDeleteModal = useCallback(() => {
    setDeleteModalOpen(true);
  }, []);

  const closeDeleteModal = useCallback((e?: React.MouseEvent | React.KeyboardEvent) => {
    if (e) {
      e.stopPropagation();
      e.preventDefault();
    }
    setDeleteModalOpen(false);
  }, []);

  const handleConfirmDelete = useCallback(async () => {
    if (!item) return;
    setIsDeleting(true);
    try {
      await onConfirm(item);
      setDeleteModalOpen(false);
      await onDeleted?.(item);
    } catch (error) {
      onError?.(error, item);
    } finally {
      setIsDeleting(false);
    }
  }, [item, onConfirm, onDeleted, onError]);

  return { deleteModalOpen, isDeleting, openDeleteModal, closeDeleteModal, handleConfirmDelete };
};
