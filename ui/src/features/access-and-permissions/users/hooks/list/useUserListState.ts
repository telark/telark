import { useEntityListState } from '../../../shared/hooks/useEntityListState';
import type { SortFieldConfig } from '../../../../../utils/layout/sort';
import type { User } from '../../models';
import { pillFor } from '../../components/display/shared/InvitePill';

const USER_SORT_FIELDS: SortFieldConfig<User>[] = [
  { key: 'username', type: 'string' },
  { key: 'fullname', type: 'string' },
  { key: 'email', type: 'string' },
  { key: 'state', type: 'string', getValue: (user) => user.status.phase },
  {
    key: 'invite',
    type: 'string',
    getValue: ({ status }) => pillFor(status).text,
  },
  { key: 'creationDate', type: 'date' },
];

export const useUserListState = (users: User[]) => useEntityListState(users, USER_SORT_FIELDS);
