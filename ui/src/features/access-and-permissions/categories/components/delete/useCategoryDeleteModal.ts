import { useCallback } from 'react';
import { useDispatch } from 'react-redux';
import { App as AntdApp } from 'antd';
import { deleteCategory } from '../../clients';
import { fetchCategoriesByScopeThunk } from '../../store';
import { labelsFor } from '../../constants';
import { HTTP_STATUS } from '../../../../../constants';
import type { ExtendedAxiosError } from '../../../../../api/client/normalize';
import type { Category } from '../../models';
import type { AppDispatch } from '../../../../../store';
import { useDeleteModal, type UseDeleteModalReturn } from '../../../shared';

interface UseCategoryDeleteModalReturn extends UseDeleteModalReturn {
  categoryName: string;
}

export const useCategoryDeleteModal = (category: Category): UseCategoryDeleteModalReturn => {
  const dispatch: AppDispatch = useDispatch();
  const { message } = AntdApp.useApp();

  const onConfirm = useCallback(
    async ({ id, scope }: Category) => {
      await deleteCategory(id);
      message.success(labelsFor(scope).MESSAGES.DELETED);
    },
    [message],
  );

  const onDeleted = useCallback(
    ({ scope }: Category) => dispatch(fetchCategoriesByScopeThunk(scope)),
    [dispatch],
  );

  const onError = useCallback(
    (error: unknown, { scope }: Category) => {
      const { normalized } = error as ExtendedAxiosError;
      // A 409 says how many items still use the category, which the generic text can't.
      message.error(
        normalized?.status === HTTP_STATUS.CONFLICT
          ? normalized.message
          : labelsFor(scope).MESSAGES.DELETE_FAILED,
      );
    },
    [message],
  );

  const modal = useDeleteModal(category, { onConfirm, onDeleted, onError });
  return { ...modal, categoryName: category.name };
};
