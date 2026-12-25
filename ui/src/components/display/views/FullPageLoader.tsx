import React from 'react';
import { FancySpinner } from '../../animation';

interface FullPageLoaderProps {
  label?: string;
  /** Defaults to filling whatever container it's placed in. */
  minHeight?: string | number;
}

/** The one loading state for a full page or route boundary, so loaders never stack. */
const FullPageLoader: React.FC<FullPageLoaderProps> = ({ label, minHeight = '100%' }) => (
  <div
    style={{
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      minHeight,
      width: '100%',
    }}
  >
    <FancySpinner label={label} showLabel={Boolean(label)} size={32} />
  </div>
);

export default FullPageLoader;
