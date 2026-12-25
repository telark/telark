import { useEntityListState } from '../../../shared/hooks/useEntityListState';
import type { SortFieldConfig } from '../../../../../utils/layout/sort';
import type { Group } from '../../models';

const GROUP_SORT_FIELDS: SortFieldConfig<Group>[] = [
  { key: 'name', type: 'string' },
  { key: 'description', type: 'string' },
  { key: 'categoryRef', type: 'string' },
  {
    key: 'userRefs',
    type: 'number',
    getValue: (item) => item.userRefs?.length || 0,
  },
  { key: 'creationDate', type: 'date' },
  { key: 'lastUpdateDate', type: 'date' },
  { key: 'createdBy', type: 'string' },
  { key: 'lastUpdatedBy', type: 'string' },
];

export const useGroupListState = (groups: Group[]) => useEntityListState(groups, GROUP_SORT_FIELDS);
