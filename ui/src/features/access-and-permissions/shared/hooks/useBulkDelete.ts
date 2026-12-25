import type React from 'react';
import { createElement, useState, useCallback } from 'react';
import { useDispatch } from 'react-redux';
import { App as AntdApp } from 'antd';
import { FancySpinner } from '../../../../components/animation';
import { CONTROL_FONT_SIZE } from '../../../../constants';
import type { AppDispatch } from '../../../../store';
import { rejectionMessage } from '../../../../utils/helpers/format';
import store from '../../../../store';
import { fetchMyPermissionsThunk } from '../../../auth/store/thunks/fetchThunks';

interface BulkDeleteTexts {
  BULK_DELETE_LOADING: (count: number) => string;
  BULK_DELETE_SUCCESS: (count: number) => string;
  BULK_DELETE_FAILED: string;
}

interface UseBulkDeleteProps {
  selected: React.Key[];
  setSelected: (keys: React.Key[]) => void;
  /** A module-level function, so the returned handler keeps its identity. */
  deleteOne: (dispatch: AppDispatch, id: string) => Promise<unknown>;
  texts: BulkDeleteTexts;
}

/** Deletes the selected groups, roles or users together, with one loading, success or failure toast. */
export const useBulkDelete = ({ selected, setSelected, deleteOne, texts }: UseBulkDeleteProps) => {
  const dispatch: AppDispatch = useDispatch();
  const { message } = AntdApp.useApp();
  const [isDeleting, setIsDeleting] = useState(false);

  const handleBulkDelete = useCallback(async () => {
    const selectedIds = selected as string[];
    if (selectedIds.length < 2) return;

    setIsDeleting(true);
    const deleteCount = selectedIds.length;
    const loadingKey = `bulk-delete-${Date.now()}`;

    try {
      message.loading({
        icon: createElement(FancySpinner, { size: CONTROL_FONT_SIZE }),
        content: texts.BULK_DELETE_LOADING(deleteCount),
        key: loadingKey,
        duration: 0,
      });

      await Promise.all(selectedIds.map((id) => deleteOne(dispatch, id)));
      // A deleted item may have been granting the current user's own permissions.
      store.dispatch(fetchMyPermissionsThunk());

      message.success({ content: texts.BULK_DELETE_SUCCESS(deleteCount), key: loadingKey });
      setSelected([]);
    } catch (error) {
      message.error({
        content: rejectionMessage(error, texts.BULK_DELETE_FAILED),
        key: loadingKey,
      });
    } finally {
      setIsDeleting(false);
    }
  }, [selected, dispatch, setSelected, deleteOne, texts, message]);

  return { isDeleting, handleBulkDelete };
};
