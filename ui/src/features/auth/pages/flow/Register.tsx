import React, { useEffect, useState } from 'react';
import { Form, App as AntdApp, Button } from 'antd';
import { useLocation, useNavigate } from 'react-router-dom';
import { useDispatch, useSelector } from 'react-redux';
import {
  clearEnrollToken,
  isEnrollLink,
  isEnrollLinkRefused,
  performRegister,
  resolveEnrollLink,
} from '../../utils/flow/register';
import { handleUserLogout } from '../../utils/logout/logout';
import { isSignedIn } from '../../utils/session/token';
import { handleAuthError, serverMessage } from '../../utils/shared/errors';
import { isWebAuthnSupported } from '../../utils/webauthn/core';
import { SentenceCase } from '../../../../utils/helpers/format';
import type { ExtendedAxiosError } from '../../../../api/client/normalize';
import { APP_ROUTES, HTTP_STATUS, SPACING } from '../../../../constants';
import { FieldError } from '../../../../components/display/inputs';
import { LOGIN_CONSTANTS } from '../../constants/login';
import { REGISTER_CONSTANTS } from '../../constants/register';
import logger from '../../../../logging';
import {
  RegisterForm,
  AuthCard,
  AuthHeader,
  AuthFooter,
  InsecureContextAlert,
} from '../../components';
import { ensureAuthConfigThunk, selectSelfRegistrationEnabled } from '../../store';
import { CoSignError, useCoSignPasskey } from '../../../bootstrap';
import type { AppDispatch } from '../../../../store';

interface EnrollFailure {
  text: string;
  final: boolean;
}

// Auth spends the link on a passkey it holds for a co-sign, so a failed co-sign can't retry either.
const enrollFailureOf = (error: unknown): EnrollFailure => {
  if (error instanceof CoSignError) {
    return { text: REGISTER_CONSTANTS.UI.ENROLL_CO_SIGN_FAILED(error.message), final: true };
  }
  if (isEnrollLinkRefused(error)) {
    return { text: REGISTER_CONSTANTS.UI.ENROLL_LINK_INVALID, final: true };
  }
  // A 409 carries the exporter's reason, and most come after auth spent the link.
  const conflict = (error as ExtendedAxiosError).normalized?.status === HTTP_STATUS.CONFLICT;
  const reason = conflict ? serverMessage(error) : undefined;
  if (reason) {
    return { text: REGISTER_CONSTANTS.UI.ENROLL_REFUSED(SentenceCase(reason)), final: true };
  }
  return { text: REGISTER_CONSTANTS.UI.ENROLL_RETRY, final: false };
};

const Register: React.FC = () => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  // An enrollment failure stays in the card: a refused or spent link can't be retried.
  const [enrollFailure, setEnrollFailure] = useState<EnrollFailure | null>(null);
  const navigate = useNavigate();
  const location = useLocation();
  // Read once and kept in state: the link leaves the address bar and history right away.
  const [{ token: enrollToken, email: enrollEmail }] = useState(() =>
    resolveEnrollLink(location.search, location.hash),
  );
  const enrolling = enrollToken !== undefined;
  const signedIn = isSignedIn();
  const { message } = AntdApp.useApp();
  const dispatch = useDispatch<AppDispatch>();
  const selfRegEnabled = useSelector(selectSelfRegistrationEnabled);
  const passkeysAvailable = isWebAuthnSupported();
  const { coSign, modal: coSignModal } = useCoSignPasskey();

  useEffect(() => {
    dispatch(ensureAuthConfigThunk());
  }, [dispatch]);

  // While signed in, the link stays in the address bar: the route keeps this page only for a link.
  useEffect(() => {
    if (!signedIn && isEnrollLink(location.pathname, location.search, location.hash)) {
      navigate(APP_ROUTES.REGISTER, { replace: true });
    }
  }, [signedIn, location, navigate]);

  // Auth lets a session win over the link, so the link's account can enroll only once it's gone.
  const signOut = () => {
    void handleUserLogout(() => navigate(APP_ROUTES.REGISTER, { replace: true }), message);
  };

  const handleRegister = async (values: { email: string; deviceName: string }) => {
    setLoading(true);
    setEnrollFailure(null);
    try {
      await performRegister(
        values.email.trim(),
        values.deviceName.trim(),
        message,
        coSign,
        () => navigate(APP_ROUTES.LOGIN),
        enrollToken,
      );
    } catch (error) {
      if (enrolling) {
        logger.warn(LOGIN_CONSTANTS.LOGS.AUTH_ERROR, error);
        const failure = enrollFailureOf(error);
        // A link that can't work again: the tab forgets it, and the page state keeps the alert.
        if (failure.final) clearEnrollToken();
        setEnrollFailure(failure);
      } else {
        handleAuthError(error, message);
      }
    } finally {
      setLoading(false);
    }
  };

  if (enrolling && signedIn) {
    return (
      <AuthCard>
        <AuthHeader
          title={REGISTER_CONSTANTS.UI.ENROLL_TITLE}
          subtitle={REGISTER_CONSTANTS.UI.ENROLL_SIGNED_IN}
        />
        <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.SM }}>
          <Button type="primary" block onClick={signOut}>
            {REGISTER_CONSTANTS.UI.SIGN_OUT}
          </Button>
          <Button block onClick={() => navigate(APP_ROUTES.HOME, { replace: true })}>
            {REGISTER_CONSTANTS.UI.BACK_TO_DASHBOARD}
          </Button>
        </div>
      </AuthCard>
    );
  }

  return (
    <AuthCard>
      {!selfRegEnabled && !enrolling ? (
        <>
          <AuthHeader
            title={REGISTER_CONSTANTS.UI.DISABLED_TITLE}
            subtitle={REGISTER_CONSTANTS.UI.DISABLED_MESSAGE}
          />
          <Button block onClick={() => navigate(APP_ROUTES.LOGIN)}>
            {REGISTER_CONSTANTS.UI.BACK_TO_LOGIN}
          </Button>
        </>
      ) : (
        <>
          <AuthHeader
            title={enrolling ? REGISTER_CONSTANTS.UI.ENROLL_TITLE : REGISTER_CONSTANTS.UI.TITLE}
            subtitle={
              enrolling ? REGISTER_CONSTANTS.UI.ENROLL_SUBTITLE : REGISTER_CONSTANTS.UI.SUBTITLE
            }
          />
          {!passkeysAvailable && <InsecureContextAlert />}
          <RegisterForm
            form={form}
            loading={loading}
            onFinish={handleRegister}
            disabled={!passkeysAvailable || enrollFailure?.final === true}
            lockedEmail={enrollEmail}
          />
          {enrollFailure && (
            <div style={{ marginTop: SPACING.SM }}>
              <FieldError warning={!enrollFailure.final} message={enrollFailure.text} />
            </div>
          )}
          {coSignModal}
          <AuthFooter
            text={REGISTER_CONSTANTS.UI.FOOTER_TEXT}
            linkText={REGISTER_CONSTANTS.UI.FOOTER_LINK}
            onLinkClick={() => navigate(APP_ROUTES.LOGIN)}
          />
        </>
      )}
    </AuthCard>
  );
};

export default Register;
