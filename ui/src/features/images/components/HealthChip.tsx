import React from 'react';
import { Tag } from 'antd';
import { TAG_CLASS } from '../../../constants';
import { IMAGES_TEXTS } from '../constants/images';
import type { ImageHealth } from '../models/images';

// FEAT-14d's 0-100 score, the score only; nothing until the field exists.
const HealthChip: React.FC<{ health?: ImageHealth }> = ({ health }) =>
  health ? (
    <Tag
      className={TAG_CLASS.AS_IS}
      aria-label={IMAGES_TEXTS.HEALTH_LABEL(health.score)}
      title={IMAGES_TEXTS.HEALTH_LABEL(health.score)}
      style={{ fontVariantNumeric: 'tabular-nums', flexShrink: 0 }}
    >
      {health.score}
    </Tag>
  ) : null;

export default HealthChip;
