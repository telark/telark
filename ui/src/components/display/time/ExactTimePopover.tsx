import React from 'react';
import { Popover } from 'antd';
import { TOOLTIP_TEXT_BUTTON } from '../../../constants';

interface ExactTimePopoverProps {
  exact: string;
  text: string;
}

// Focusable and labeled, so keyboard, touch and screen reader users get the absolute time too.
const ExactTimePopover: React.FC<ExactTimePopoverProps> = ({ exact, text }) => (
  <Popover content={exact} trigger={['hover', 'focus']}>
    <button type="button" aria-label={exact} style={TOOLTIP_TEXT_BUTTON}>
      {text}
    </button>
  </Popover>
);

export default ExactTimePopover;
