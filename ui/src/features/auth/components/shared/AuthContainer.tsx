// From 992px (lg): brand panel | auth in even halves; below: a compact banner over the card.
import React from 'react';
import { Row, Col, Grid } from 'antd';
import { DEFAULT_COLORS, PAGE_COLORS, SPACING } from '../../../../constants';

const { useBreakpoint } = Grid;

interface AuthContainerProps {
  children: React.ReactNode;
  leftPanel?: React.ReactNode;
  compactBanner?: React.ReactNode;
}

export const AuthContainer: React.FC<AuthContainerProps> = ({
  children,
  leftPanel,
  compactBanner,
}) => {
  const screens = useBreakpoint();
  const showLeftPanel = !!leftPanel && !!screens.lg;
  const showBanner = !!compactBanner && !screens.lg;

  if (leftPanel) {
    return (
      <div
        style={{
          minHeight: '100vh',
          display: 'flex',
          flexDirection: 'column',
          background: `var(--auth-right-bg, ${DEFAULT_COLORS.AUTH_LIGHT_BG})`,
        }}
      >
        {showBanner && (
          <div
            // 14: the banner's vertical padding sits between MD and LG.
            style={{
              // The brand panel is dark in both themes.
              background: PAGE_COLORS.dark.PAGE_BG,
              padding: `14px ${SPACING.XXL}px`,
              display: 'flex',
              alignItems: 'center',
            }}
          >
            {compactBanner}
          </div>
        )}
        <Row style={{ flex: 1 }}>
          {showLeftPanel && (
            <Col
              lg={12}
              // 48: the brand panel's padding sits above XXXL.
              style={{
                background: PAGE_COLORS.dark.PAGE_BG,
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                padding: '48px',
                minHeight: '100vh',
              }}
            >
              {leftPanel}
            </Col>
          )}
          <Col
            xs={24}
            lg={showLeftPanel ? 12 : 24}
            // 40: the card column's vertical padding sits above XXXL.
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              background: `var(--auth-right-bg, ${DEFAULT_COLORS.AUTH_LIGHT_BG})`,
              padding: `40px ${SPACING.XL}px`,
              minHeight: showBanner ? 'calc(100vh - 52px)' : '100vh',
            }}
          >
            {children}
          </Col>
        </Row>
      </div>
    );
  }

  return (
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        minHeight: '100vh',
        background: `var(--auth-right-bg, ${DEFAULT_COLORS.AUTH_LIGHT_BG})`,
        padding: SPACING.XL,
      }}
    >
      {children}
    </div>
  );
};
