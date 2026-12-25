import React, { ReactNode } from 'react';
import { Typography } from 'antd';
import { BugOutlined } from '@ant-design/icons';
import {
  DEFAULT_COLORS,
  HAIRLINE,
  MONOSPACE_CLASS,
  withAlpha,
  FONT_SIZE,
  FONT_WEIGHT,
  RADIUS,
  SPACING,
} from '../../constants';
import { isDevelopment } from '../../utils/helpers/env';

const { Title, Text } = Typography;

// The app-wide screen is larger than a feature's. Off scale, kept exact: icon 32 (above H1).
const SIZES = {
  app: {
    maxWidth: 600,
    badge: 80,
    icon: 32,
    shadow: `0 8px 20px ${withAlpha(DEFAULT_COLORS.DANGER, 0.3)}`,
    titleLevel: 2,
    titleGap: SPACING.LG,
    titleWeight: FONT_WEIGHT.BOLD,
    detailsPadding: SPACING.LG,
    detailsFontSize: FONT_SIZE.SM,
  },
  feature: {
    maxWidth: 500,
    badge: 64,
    icon: FONT_SIZE.H2,
    shadow: `0 4px 12px ${withAlpha(DEFAULT_COLORS.DANGER, 0.2)}`,
    titleLevel: 3,
    titleGap: SPACING.MD,
    titleWeight: FONT_WEIGHT.SEMIBOLD,
    detailsPadding: SPACING.MD,
    detailsFontSize: FONT_SIZE.XS,
  },
} as const;

interface ErrorFallbackProps {
  size: keyof typeof SIZES;
  title: ReactNode;
  description?: ReactNode;
  error?: Error;
  children: ReactNode;
}

const ErrorFallback: React.FC<Readonly<ErrorFallbackProps>> = ({
  size,
  title,
  description,
  error,
  children,
}) => {
  const s = SIZES[size];
  return (
    <div style={{ textAlign: 'center', maxWidth: s.maxWidth, width: '100%' }}>
      <div
        style={{
          width: s.badge,
          height: s.badge,
          borderRadius: '50%',
          background: DEFAULT_COLORS.DANGER,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          margin: `0 auto ${SPACING.XXL}px`,
          boxShadow: s.shadow,
        }}
      >
        <BugOutlined style={{ fontSize: s.icon, color: DEFAULT_COLORS.PILL_TEXT }} />
      </div>

      <Title
        level={s.titleLevel}
        style={{
          margin: `0 0 ${s.titleGap}px`,
          color: DEFAULT_COLORS.TEXT_ON_SURFACE,
          fontWeight: s.titleWeight,
        }}
      >
        {title}
      </Title>

      {description && (
        <Text
          style={{
            display: 'block',
            marginBottom: SPACING.XXL,
            fontSize: FONT_SIZE.BASE,
            color: DEFAULT_COLORS.TEXT_ON_SURFACE_MUTED,
          }}
        >
          {description}
        </Text>
      )}

      {isDevelopment() && error && (
        <div
          style={{
            background: DEFAULT_COLORS.SURFACE_SUBTLE,
            border: HAIRLINE.SURFACE_BORDER_LIGHT,
            borderRadius: RADIUS.MD,
            margin: `0 0 ${SPACING.XXL}px`,
            textAlign: 'left',
            padding: s.detailsPadding,
          }}
        >
          <Text
            className={MONOSPACE_CLASS}
            style={{
              fontSize: s.detailsFontSize,
              color: DEFAULT_COLORS.TEXT_ON_SURFACE_MUTED,
              whiteSpace: 'pre-wrap',
              wordBreak: 'break-word',
            }}
          >
            {error.toString()}
          </Text>
        </div>
      )}

      <div style={{ display: 'flex', gap: SPACING.MD, justifyContent: 'center', flexWrap: 'wrap' }}>
        {children}
      </div>
    </div>
  );
};

export default ErrorFallback;
