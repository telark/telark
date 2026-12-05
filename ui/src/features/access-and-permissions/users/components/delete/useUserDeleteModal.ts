import { useCallback } from 'react';
import { useDispatch } from 'react-redux';
import { App as AntdApp } from 'antd';
import { deleteUserThunk } from '../../store';
import type { AppDispatch } from '../../../../../store';
import store from '../../../../../store';
import { fetchMyPermissionsThunk } from '../../../../auth/store/thunks/fetchThunks';
import type { User } from '../../models';
import { USERS_CONSTANTS as UC } from '../../constants';
import { rejectionMessage } from '../../../../../utils/helpers/format';
import { useDeleteModal, type UseDeleteModalReturn } from '../../../shared';

interface UseUserDeleteModalReturn extends UseDeleteModalReturn {
  userName: string;
}

export const useUserDeleteModal = (user: User | null): UseUserDeleteModalReturn => {
  const dispatch: AppDispatch = useDispatch();
  const { message } = AntdApp.useApp();

  const onConfirm = useCallback(
    async (target: User) => {
      await dispatch(deleteUserThunk(target.id)).unwrap();
      store.dispatch(fetchMyPermissionsThunk());
      message.success(UC.LABELS.MESSAGES.DELETED(target.fullname || target.username));
    },
    [dispatch, message],
  );

  const onError = useCallback(
    (error: unknown) => {
      message.error(rejectionMessage(error, UC.LABELS.MESSAGES.DELETE_FAILED));
    },
    [message],
  );

  const modal = useDeleteModal(user, { onConfirm, onError });
  return { ...modal, userName: user?.fullname || user?.username || '' };
};
