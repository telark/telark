import { useCallback, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import type { AppDispatch, RootState } from '../../../store';
import { clearDetails, fetchApplicationDetailsThunk } from '../store';
import { POLL_INTERVAL_MS } from '../../../constants';
import { pollWhileVisible } from '../../../utils/helpers/poll';

export function useApplicationDetails(name?: string) {
  const dispatch: AppDispatch = useDispatch();
  const { details, error } = useSelector((s: RootState) => s.applications);

  useEffect(() => {
    if (!name) return;
    void dispatch(fetchApplicationDetailsThunk(name));
    return () => {
      dispatch(clearDetails());
    };
  }, [dispatch, name]);

  useEffect(() => {
    if (!name) return;
    return pollWhileVisible(
      () => void dispatch(fetchApplicationDetailsThunk(name)),
      POLL_INTERVAL_MS,
    );
  }, [dispatch, name]);

  const refresh = useCallback(() => {
    if (!name) return;
    void dispatch(fetchApplicationDetailsThunk(name));
  }, [dispatch, name]);

  return { details, error, refresh };
}
