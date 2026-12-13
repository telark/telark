import { USERS_CONSTANTS as UC } from '../../constants';
import { useListFilters } from '../../../shared';

// The status filter starts on "all", which filters nothing.
const FILTER_DEFAULTS = { [UC.KEYS.FILTER_STATUS]: UC.KEYS.FILTER_STATUS_ALL };

export const useUserFilters = () => useListFilters(FILTER_DEFAULTS);
