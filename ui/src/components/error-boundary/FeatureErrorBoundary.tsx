import React, { Component, ErrorInfo, ReactNode } from 'react';
import { Button, ConfigProvider } from 'antd';
import { ReloadOutlined, HomeOutlined } from '@ant-design/icons';
import { useNavigate, useLocation } from 'react-router-dom';
import {
  DEFAULT_COLORS,
  FEATURE_ERROR_BOUNDARY_TEXT as T,
  OVERLAY_THEME,
  PANEL_SURFACE_CLASS,
  STORE_MESSAGES,
  SPACING,
  APP_ROUTES,
  Z_INDEX,
} from '../../constants';
import logger from '../../logging';
import ErrorFallback from './ErrorFallback';

interface State {
  hasError: boolean;
  error?: Error;
}

interface Props {
  children: ReactNode;
  featureName?: string;
  onReset?: () => void;
}

// A light surface over the dark page, so it takes the panel theme like BaseModal does.
const ErrorSurface: React.FC<{ children: ReactNode }> = ({ children }) => (
  <ConfigProvider theme={OVERLAY_THEME}>
    <div
      className={PANEL_SURFACE_CLASS}
      style={{
        // Off scale, kept exact: padding 40 (above XXXL).
        position: 'absolute',
        top: 0,
        left: 0,
        right: 0,
        bottom: 0,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: `40px ${SPACING.XL}px`,
        background: DEFAULT_COLORS.SURFACE_WHITE,
        zIndex: Z_INDEX.SECTION_OVERLAY,
        overflow: 'auto',
      }}
    >
      {children}
    </div>
  </ConfigProvider>
);

class FeatureErrorBoundaryClass extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo): void {
    const featureContext = this.props.featureName ? `[${this.props.featureName}] ` : '';
    logger.error(`${featureContext}${STORE_MESSAGES.ERROR_BOUNDARY}`, error, errorInfo);
  }

  handleReset = () => {
    this.setState({ hasError: false, error: undefined });
    if (this.props.onReset) {
      this.props.onReset();
    }
  };

  render() {
    if (this.state.hasError) {
      return (
        <ErrorSurface>
          <ErrorFallback
            size="feature"
            title={this.props.featureName ? T.TITLE(this.props.featureName) : T.TITLE_FALLBACK}
            description={T.DESCRIPTION}
            error={this.state.error}
          >
            <Button
              type="primary"
              icon={<ReloadOutlined />}
              onClick={this.handleReset}
              style={{
                background: DEFAULT_COLORS.SUCCESS,
                border: 'none',
              }}
            >
              {T.TRY_AGAIN}
            </Button>
            <FeatureErrorBoundaryNavigateButton onReset={this.handleReset} />
          </ErrorFallback>
        </ErrorSurface>
      );
    }

    return this.props.children;
  }
}

// Separate component to use hooks
const FeatureErrorBoundaryNavigateButton: React.FC<{ onReset: () => void }> = ({ onReset }) => {
  const navigate = useNavigate();
  // The boundary is keyed by pathname, so navigating to the current page would not reset it.
  const { pathname } = useLocation();

  return (
    <Button
      icon={<HomeOutlined />}
      onClick={() => (pathname === APP_ROUTES.HOME ? onReset() : navigate(APP_ROUTES.HOME))}
    >
      {T.GO_TO_DASHBOARD}
    </Button>
  );
};

const FeatureErrorBoundary: React.FC<Props> = (props) => {
  const location = useLocation();
  return (
    <div style={{ position: 'relative', height: '100%', width: '100%', minHeight: '100%' }}>
      <FeatureErrorBoundaryClass key={location.pathname} {...props} />
    </div>
  );
};

export default FeatureErrorBoundary;
