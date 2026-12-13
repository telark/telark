import React, { memo } from 'react';
import { Tag } from 'antd';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  LINE_HEIGHT,
  SPACING,
  TAG_CLASS,
  getPillColor,
} from '../../../../constants';
import type { VerdictSummary } from '../../utils/compare';

// The pill names the change that leads, the sentence says what was observed with the after version,
// and the line under it says how far to trust it.
const CompareVerdictLine: React.FC<{ summary: VerdictSummary }> = memo(({ summary }) => (
  <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XS }}>
    <div style={{ display: 'flex', gap: SPACING.MD, alignItems: 'center', flexWrap: 'wrap' }}>
      <Tag className={TAG_CLASS.MEDIUM} color={getPillColor(summary.accent)}>
        {summary.pill}
      </Tag>
      <span
        style={{
          flex: 1,
          minWidth: 0,
          fontSize: FONT_SIZE.BASE,
          color: DEFAULT_COLORS.TEXT_PRIMARY,
        }}
      >
        {summary.sentence}
      </span>
    </div>
    {summary.context && (
      <span
        style={{
          fontSize: FONT_SIZE.SM,
          lineHeight: LINE_HEIGHT.BASE,
          color: DEFAULT_COLORS.TEXT_MUTED,
        }}
      >
        {summary.context}
      </span>
    )}
  </div>
));

CompareVerdictLine.displayName = 'CompareVerdictLine';

export default CompareVerdictLine;
