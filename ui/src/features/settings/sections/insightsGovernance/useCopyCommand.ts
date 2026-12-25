import { useCallback } from 'react';
import { App as AntdApp } from 'antd';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';

// Copies a command hint's command and says whether the browser allowed it.
export const useCopyCommand = () => {
  const { message } = AntdApp.useApp();
  return useCallback(
    (command: string) => {
      globalThis.navigator.clipboard.writeText(command).then(
        () => message.success(C.MESSAGES.COPIED),
        () => message.error(C.MESSAGES.COPY_FAILED),
      );
    },
    [message],
  );
};
