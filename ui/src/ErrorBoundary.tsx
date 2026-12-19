import { Component, ErrorInfo, ReactNode } from 'react';
import { Button } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { DEFAULT_COLORS, STORE_MESSAGES, Z_INDEX, FONT_WEIGHT, SPACING } from './constants';
import ErrorFallback from './components/error-boundary/ErrorFallback';
import logger from './logging';

interface State {
  hasError: boolean;
  error?: Error;
}

interface Props {
  children: ReactNode;
}

class ErrorBoundary extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo): void {
    logger.error(STORE_MESSAGES.ERROR_BOUNDARY, error, errorInfo);
  }

  handleReload = () => {
    globalThis.location.reload();
  };

  render() {
    if (this.state.hasError) {
      return (
        <div
          style={{
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            background: DEFAULT_COLORS.SURFACE_WHITE,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            padding: SPACING.XL,
            zIndex: Z_INDEX.APP_ERROR,
          }}
        >
          <ErrorFallback size="app" title="Oops! Something went wrong" error={this.state.error}>
            <Button
              type="primary"
              icon={<ReloadOutlined />}
              onClick={this.handleReload}
              style={{
                background: DEFAULT_COLORS.SUCCESS,
                border: 'none',
                padding: `0 ${SPACING.XXL}px`,
                fontWeight: FONT_WEIGHT.SEMIBOLD,
              }}
            >
              Reload Page
            </Button>
          </ErrorFallback>
        </div>
      );
    }

    return this.props.children;
  }
}

export default ErrorBoundary;
