import React, { useEffect, useRef, useState } from 'react';
import { Form, App as AntdApp, Button, Divider, Input } from 'antd';
import { KeyOutlined } from '@ant-design/icons';
import { useLocation, useNavigate } from 'react-router-dom';
import { useDispatch, useSelector } from 'react-redux';
import { performLogin, type OrphanedPasskeysInfo } from '../../utils/flow/login';
import { redirectToGoogle } from '../../utils/flow/google';
import { getUserFriendlyErrorMessage } from '../../utils/shared/errors';
import { isWebAuthnSupported } from '../../utils/webauthn/core';
import { setCurrentUser } from '../../utils/session/user';
import { loginWithPassword } from '../../clients/login';
import { logout } from '../../clients/logout';
import { FieldError } from '../../../../components/display/inputs';
import type { ExtendedAxiosError } from '../../../../api/client/normalize';
import {
  APP_ROUTES,
  BUTTON_CONFIGS,
  DEFAULT_COLORS,
  GOOGLE_BRAND_COLORS,
  FONT_WEIGHT,
  SPACING,
  FONT_SIZE,
  HTTP_STATUS,
} from '../../../../constants';
import { LOGIN_CONSTANTS } from '../../constants/login';
import { AUTH_SUCCESS_MESSAGES } from '../../constants';
import { GoogleIcon } from '../../../../components/display/icons/GoogleIcon';
import {
  LoginForm,
  AuthCard,
  AuthHeader,
  AuthFooter,
  AuthForm,
  OrphanedPasskeysModal,
  InsecureContextAlert,
} from '../../components';
import {
  ensureAuthConfigThunk,
  fetchMyPermissionsThunk,
  selectAuthConfigState,
  selectGoogleClientID,
  selectSelfRegistrationEnabled,
} from '../../store';
import { selectRbacEnabled } from '../../store/slices/authConfigSlice';
import type { AppDispatch } from '../../../../store';
import type { LoginLocationState } from '../../models';

const { PASSWORD } = LOGIN_CONSTANTS;

// One generic answer for a wrong password: the form never says more than the server does.
const passwordFailureMessage = (error: unknown): string => {
  const normalized = (error as ExtendedAxiosError)?.normalized;
  if (!normalized) return error instanceof Error ? error.message : PASSWORD.FAILED;
  const { status } = normalized;
  if (status === HTTP_STATUS.UNAUTHORIZED) return PASSWORD.INVALID;
  if (status === HTTP_STATUS.TOO_MANY_REQUESTS) return PASSWORD.RATE_LIMITED;
  return PASSWORD.FAILED;
};

const inputStyle = {
  borderColor: `var(--auth-card-border, ${DEFAULT_COLORS.AUTH_LIGHT_BORDER})`,
  background: `var(--auth-input-bg, ${DEFAULT_COLORS.AUTH_LIGHT_CARD_BG})`,
  color: `var(--auth-text-primary, ${DEFAULT_COLORS.AUTH_LIGHT_TEXT})`,
};

// Single-admin mode: the admin signs in with the generated password.
const PasswordLogin: React.FC = () => {
  const [form] = Form.useForm<{ password: string }>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { message } = AntdApp.useApp();

  const handleFinish = async ({ password }: { password: string }) => {
    setError(null);
    setLoading(true);
    try {
      const response = await loginWithPassword(password);
      if (!response.user || !setCurrentUser(response.user)) {
        logout().catch(() => undefined);
        throw new Error(LOGIN_CONSTANTS.SESSION.SET_FAILED);
      }
      await dispatch(fetchMyPermissionsThunk());
      message.success(AUTH_SUCCESS_MESSAGES.LOGIN_SUCCESS);
      navigate(APP_ROUTES.HOME);
    } catch (err) {
      form.resetFields();
      setError(passwordFailureMessage(err));
      setLoading(false);
    }
  };

  return (
    <AuthCard>
      <AuthHeader title={LOGIN_CONSTANTS.UI.TITLE} subtitle={PASSWORD.SUBTITLE} />
      <AuthForm form={form} onFinish={handleFinish}>
        <Form.Item
          name="password"
          rules={[{ required: true, message: PASSWORD.REQUIRED }]}
          style={{ marginBottom: SPACING.MD }}
        >
          <Input.Password
            placeholder={PASSWORD.PLACEHOLDER}
            aria-label={PASSWORD.PLACEHOLDER}
            autoComplete="current-password"
            autoFocus
            style={inputStyle}
          />
        </Form.Item>
        <Button
          type="primary"
          htmlType="submit"
          loading={loading}
          block
          style={{
            fontWeight: FONT_WEIGHT.SEMIBOLD,
            background: DEFAULT_COLORS.SUCCESS,
            borderColor: DEFAULT_COLORS.SUCCESS,
            color: BUTTON_CONFIGS.PRIMARY_BUTTON.TEXT_COLOR,
          }}
        >
          {PASSWORD.SUBMIT}
        </Button>
        {error && (
          <div style={{ marginTop: SPACING.SM }}>
            <FieldError message={error} />
          </div>
        )}
      </AuthForm>
    </AuthCard>
  );
};

const PasskeyLogin: React.FC = () => {
  const [form] = Form.useForm();
  const location = useLocation();
  // Set by the Google callback; the alert lives in the passkey form, so that opens with it.
  const redirectError = (location.state as LoginLocationState | null)?.loginError ?? null;
  const [loading, setLoading] = useState(false);
  const [googleLoading, setGoogleLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [orphanedInfo, setOrphanedInfo] = useState<OrphanedPasskeysInfo | null>(null);
  const [showPasskeyForm, setShowPasskeyForm] = useState(redirectError !== null);
  const [passkeyError, setPasskeyError] = useState<string | null>(redirectError);

  const googleClientID = useSelector(selectGoogleClientID);
  const selfRegEnabled = useSelector(selectSelfRegistrationEnabled);
  const navigate = useNavigate();
  const { message } = AntdApp.useApp();

  const isMountedRef = useRef(true);
  useEffect(() => {
    // StrictMode and Fast Refresh run this cleanup and then the setup again.
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
    };
  }, []);

  // The state above already holds the message: drop it from the history entry so a reload
  // or a return to this entry doesn't show it again.
  useEffect(() => {
    if (redirectError !== null) navigate(location, { replace: true, state: null });
  }, [redirectError, location, navigate]);

  const handleLogin = async (values: { email: string }) => {
    setPasskeyError(null);
    setLoading(true);
    try {
      await performLogin(
        values.email.trim(),
        message,
        () => navigate(APP_ROUTES.HOME),
        (info) => {
          if (!isMountedRef.current) return;
          setOrphanedInfo(info);
          setModalOpen(true);
        },
      );
    } catch (error) {
      if (isMountedRef.current) setPasskeyError(getUserFriendlyErrorMessage(error));
    } finally {
      if (isMountedRef.current) setLoading(false);
    }
  };

  const handleRetry = async () => {
    setModalOpen(false);
    setLoading(true);
    try {
      const values = form.getFieldsValue();
      await performLogin(
        values.email.trim(),
        message,
        () => navigate(APP_ROUTES.HOME),
        (info) => {
          if (!isMountedRef.current) return;
          setOrphanedInfo(info);
          setModalOpen(true);
        },
      );
    } catch (error) {
      if (isMountedRef.current) setPasskeyError(getUserFriendlyErrorMessage(error));
    } finally {
      if (isMountedRef.current) setLoading(false);
    }
  };

  // Without a session the account's passkeys can't be removed, and registration refuses
  // existing accounts, so only an administrator can restore access.
  const handleLostPasskey = () => {
    setModalOpen(false);
    setOrphanedInfo(null);
    setPasskeyError(LOGIN_CONSTANTS.MESSAGES.LOST_PASSKEY);
  };

  const handleCancel = () => {
    setModalOpen(false);
    setOrphanedInfo(null);
  };

  const handleGoogleLogin = () => {
    if (!googleClientID) return;
    setGoogleLoading(true);
    redirectToGoogle(googleClientID).catch(() => {
      if (isMountedRef.current) setGoogleLoading(false);
    });
  };

  const isAnyLoading = loading || googleLoading;
  const passkeysAvailable = isWebAuthnSupported();

  return (
    <>
      <AuthCard>
        <AuthHeader title={LOGIN_CONSTANTS.UI.TITLE} subtitle={LOGIN_CONSTANTS.UI.SUBTITLE} />
        {!passkeysAvailable && <InsecureContextAlert />}

        {!showPasskeyForm ? (
          <Button
            block
            onClick={() => setShowPasskeyForm(true)}
            disabled={isAnyLoading || !passkeysAvailable}
            style={{
              fontWeight: FONT_WEIGHT.SEMIBOLD,
              background: DEFAULT_COLORS.SUCCESS,
              borderColor: DEFAULT_COLORS.SUCCESS,
              color: BUTTON_CONFIGS.PRIMARY_BUTTON.TEXT_COLOR,
              gap: SPACING.SM,
            }}
          >
            <KeyOutlined />
            {LOGIN_CONSTANTS.UI.BUTTON_TEXT}
          </Button>
        ) : (
          <LoginForm form={form} loading={loading} onFinish={handleLogin} error={passkeyError} />
        )}

        {googleClientID && (
          <Divider
            plain
            // 14: the divider's vertical margin sits between MD and LG.
            style={{
              color: `var(--auth-text-muted, ${DEFAULT_COLORS.AUTH_LIGHT_TEXT_MUTED})`,
              fontSize: FONT_SIZE.XS,
              margin: '14px 0',
              borderColor: `var(--auth-divider, ${DEFAULT_COLORS.AUTH_LIGHT_DIVIDER})`,
            }}
          >
            {LOGIN_CONSTANTS.UI.GOOGLE_OR_SEPARATOR}
          </Divider>
        )}

        {googleClientID && (
          <Button
            block
            onClick={handleGoogleLogin}
            loading={googleLoading}
            disabled={loading}
            style={{
              fontWeight: FONT_WEIGHT.MEDIUM,
              background: GOOGLE_BRAND_COLORS.BUTTON_BG,
              borderColor: GOOGLE_BRAND_COLORS.BUTTON_BORDER,
              color: GOOGLE_BRAND_COLORS.BUTTON_TEXT,
              gap: SPACING.SM,
            }}
            icon={!googleLoading ? <GoogleIcon /> : undefined}
          >
            {googleLoading
              ? LOGIN_CONSTANTS.UI.GOOGLE_BUTTON_LOADING
              : LOGIN_CONSTANTS.UI.GOOGLE_BUTTON_TEXT}
          </Button>
        )}

        {selfRegEnabled ? (
          <AuthFooter
            text={LOGIN_CONSTANTS.UI.FOOTER_TEXT}
            linkText={LOGIN_CONSTANTS.UI.FOOTER_LINK}
            onLinkClick={() => navigate(APP_ROUTES.REGISTER)}
          />
        ) : (
          <AuthFooter
            text={LOGIN_CONSTANTS.UI.NO_SELF_REGISTRATION_FOOTER_TEXT}
            linkText={LOGIN_CONSTANTS.UI.INSTALL_NOTES_LINK}
            linkHref={LOGIN_CONSTANTS.UI.INSTALL_NOTES_URL}
          />
        )}
      </AuthCard>

      <OrphanedPasskeysModal
        open={modalOpen}
        errorName={orphanedInfo?.errorName}
        onRetry={handleRetry}
        onLostPasskey={handleLostPasskey}
        onCancel={handleCancel}
      />
    </>
  );
};

// Nothing until the config answers: the two modes show different cards.
const Login: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const { initialized } = useSelector(selectAuthConfigState);
  const rbacEnabled = useSelector(selectRbacEnabled);

  useEffect(() => {
    dispatch(ensureAuthConfigThunk());
  }, [dispatch]);

  if (!initialized) return null;
  return rbacEnabled ? <PasskeyLogin /> : <PasswordLogin />;
};

export default Login;
