import React, { useState } from 'react';
import { ConfigProvider, Tabs, Tooltip, type ThemeConfig } from 'antd';
import { CodeOutlined, CopyOutlined } from '@ant-design/icons';
import { SettingsField } from '../../components/SettingsFields';
import { KEYBOARD_TOOLTIP_TRIGGER, MONOSPACE_CLASS, PANEL_TABS_THEME } from '../../../../constants';
import { COMMAND_BLOCK_CLASS as B, INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import './commandHint.css';

type Tool = 'cli' | 'helm';
const TOOL_LABELS: Record<Tool, string> = {
  cli: C.LABELS.COMMAND_TABS.CLI,
  helm: C.LABELS.COMMAND_TABS.HELM,
};

interface CommandHintProps {
  text: string;
  cli: string;
  helm: string;
  onCopy: (command: string) => void;
}

// The panel views' tab sizes; the colors stay the page tabs' from App.tsx.
const TABS_THEME: ThemeConfig = {
  components: {
    Tabs: {
      titleFontSize: PANEL_TABS_THEME.titleFontSize,
      horizontalItemPadding: PANEL_TABS_THEME.horizontalItemPadding,
      horizontalItemGutter: PANEL_TABS_THEME.horizontalItemGutter,
    },
  },
};

const wordClass = (word: string, first: boolean): string | undefined => {
  if (first) return `${B}__cmd`;
  return word.startsWith('-') || word.startsWith('\\') ? `${B}__flag` : undefined;
};

// The program name in bold and the flags muted, behind a prompt the copy leaves out.
const CommandBody: React.FC<{ command: string }> = ({ command }) => (
  <pre className={`${MONOSPACE_CLASS} ${B}__body`}>
    <span aria-hidden className={`${B}__prompt`}>
      $
    </span>
    {command.split(' ').map((word, index, words) => (
      // The words of a fixed command never reorder, so their place is their identity.
      <React.Fragment key={`${index}:${word}`}>
        <span className={wordClass(word, index === 0)}>{word}</span>
        {index < words.length - 1 ? ' ' : null}
      </React.Fragment>
    ))}
  </pre>
);

// One code block for the two ways to run a change: the telark CLI first, Helm on its tab.
const CommandHint: React.FC<CommandHintProps> = ({ text, cli, helm, onCopy }) => {
  const [tool, setTool] = useState<Tool>('cli');
  const command = tool === 'cli' ? cli : helm;
  const copy = (
    <Tooltip title={C.LABELS.COPY_BUTTON} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
      <button
        type="button"
        className={`${B}__copy`}
        aria-label={`${C.LABELS.COPY_BUTTON} ${TOOL_LABELS[tool]}`}
        onClick={() => onCopy(command)}
      >
        <CopyOutlined />
      </button>
    </Tooltip>
  );
  return (
    <SettingsField label={text}>
      <div role="group" aria-label={text} className={B}>
        <ConfigProvider theme={TABS_THEME}>
          <Tabs
            activeKey={tool}
            onChange={(key) => setTool(key as Tool)}
            destroyOnHidden
            tabBarExtraContent={{
              left: <CodeOutlined aria-hidden className={`${B}__icon`} />,
              right: copy,
            }}
            items={[
              {
                key: 'cli',
                label: TOOL_LABELS.cli,
                children: <CommandBody command={cli} />,
              },
              {
                key: 'helm',
                label: TOOL_LABELS.helm,
                children: <CommandBody command={helm} />,
              },
            ]}
          />
        </ConfigProvider>
      </div>
    </SettingsField>
  );
};

export default CommandHint;
