import React from 'react';
import { Button, Input, Space } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { DEFAULT_COLORS, FORM_LABEL_GAP } from '../../../../constants';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';

interface CommandHintProps {
  text: string;
  command: string;
  onCopy: (command: string) => void;
}

const CommandHint: React.FC<CommandHintProps> = ({ text, command, onCopy }) => (
  <div style={{ display: 'flex', flexDirection: 'column', gap: FORM_LABEL_GAP }}>
    <div style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{text}</div>
    <Space.Compact style={{ width: '100%' }}>
      <Input readOnly aria-label={text} value={command} />
      <Button
        icon={<CopyOutlined />}
        aria-label={`${C.LABELS.COPY_BUTTON} ${command}`}
        onClick={() => onCopy(command)}
      >
        {C.LABELS.COPY_BUTTON}
      </Button>
    </Space.Compact>
  </div>
);

export default CommandHint;
