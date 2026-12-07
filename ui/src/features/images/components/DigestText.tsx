import React, { memo } from 'react';
import { App as AntdApp, Button, Tooltip } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  MONOSPACE_CLASS,
  ROW_ICON_BUTTON_SIZE,
  SPACING,
} from '../../../constants';
import { IMAGE_DETAIL_TEXTS as T } from '../constants/images';
import { shortDigest } from '../utils/images';

const copyButtonStyle: React.CSSProperties = {
  width: ROW_ICON_BUTTON_SIZE,
  height: ROW_ICON_BUTTON_SIZE,
  flexShrink: 0,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

// The digest cut to 12 characters, the full value on hover and one click to copy it.
const DigestText: React.FC<{ digest: string }> = memo(({ digest }) => {
  const { message } = AntdApp.useApp();
  const copy = () => {
    navigator.clipboard.writeText(digest).then(
      () => message.success(T.COPIED),
      () => message.error(T.COPY_FAILED),
    );
  };
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.XXS }}>
      <span className={MONOSPACE_CLASS} title={digest} style={{ fontSize: FONT_SIZE.SM }}>
        {shortDigest(digest)}
      </span>
      <Tooltip title={T.COPY_TOOLTIP}>
        <Button
          type="text"
          icon={<CopyOutlined />}
          aria-label={T.COPY_LABEL(digest)}
          onClick={copy}
          style={copyButtonStyle}
        />
      </Tooltip>
    </span>
  );
});

DigestText.displayName = 'DigestText';

export default DigestText;
