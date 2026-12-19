import { useEntityListState } from '../../../shared/hooks/useEntityListState';
import type { SortFieldConfig } from '../../../../../utils/layout/sort';
import type { Role } from '../../models';
import { ROLES_CONSTANTS as RC } from '../../constants';

const ROLE_SORT_FIELDS: SortFieldConfig<Role>[] = [
  { key: RC.KEYS.NAME, type: 'string' },
  { key: RC.KEYS.TYPE, type: 'string' },
  { key: RC.KEYS.STATUS, type: 'string' },
  { key: RC.KEYS.CREATED_AT, type: 'date', getValue: (r) => r.creationDate },
];

export const useRoleListState = (roles: Role[]) => useEntityListState(roles, ROLE_SORT_FIELDS);
