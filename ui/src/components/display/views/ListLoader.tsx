import React from 'react';
import { LIST_PAGE } from '../../../constants/shared/pages';
import { FancySpinner } from '../../animation';

// A list's or table's loading state, centered in the room its first rows take.
const ListLoader: React.FC = () => (
  <div
    style={{
      display: 'flex',
      justifyContent: 'center',
      alignItems: 'center',
      minHeight: LIST_PAGE.LOADING_MIN_HEIGHT_PX,
    }}
  >
    <FancySpinner size={LIST_PAGE.LOADING_SPINNER_PX} showLabel />
  </div>
);

export default ListLoader;
