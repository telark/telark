import { useCallback } from 'react';
import { useGroupMutations } from '../../hooks';
import type { Group } from '../../models';
import { GROUPS_CONSTANTS as GC } from '../../constants';
import { useDeleteModal, type UseDeleteModalReturn } from '../../../shared';

interface UseGroupDeleteModalReturn extends UseDeleteModalReturn {
  groupName: string;
  deleteImpact?: string;
}

const groupDeleteImpact = (group: Group | null): string | undefined => {
  const members = new Set(group?.userRefs ?? []).size;
  const roles = new Set(group?.roleRefs ?? []).size;
  return members + roles > 0 ? GC.LABELS.ACTIONS.DELETE_IMPACT(members, roles) : undefined;
};

export const useGroupDeleteModal = (group: Group | null): UseGroupDeleteModalReturn => {
  const { handleDelete } = useGroupMutations();
  // No onError: handleDelete shows its own error.
  const onConfirm = useCallback((target: Group) => handleDelete(target.id), [handleDelete]);
  const modal = useDeleteModal(group, { onConfirm });

  return {
    ...modal,
    groupName: group?.name || '',
    deleteImpact: groupDeleteImpact(group),
  };
};
