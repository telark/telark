import React from 'react';
import { Tooltip } from 'antd';

/** A Manage menu item's label, with the reason it is denied on hover. */
export const manageItemLabel = (label: string, allowed: boolean, deniedTooltip: string) =>
  allowed ? (
    label
  ) : (
    <Tooltip title={deniedTooltip}>
      <span style={{ pointerEvents: 'all' }}>{label}</span>
    </Tooltip>
  );
