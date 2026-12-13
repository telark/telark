import React, { memo, useCallback, useEffect, useMemo, useState } from 'react';
import { Alert, Input, Tooltip, App as AntdApp } from 'antd';
import SettingsCard from '../../components/SettingsCard';
import {
  SettingsField,
  SettingsStack,
  SettingsSubsectionHeader,
  SettingsToggle,
} from '../../components/SettingsFields';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import type { ToolbarConfig } from '../../../../interfaces/layout/toolbar';
import { Client, authApiClient } from '../../../../api';
import { Endpoints, FORM_LABEL_GAP, INPUT_LIMITS } from '../../../../constants';
import { inputGuard } from '../../../../utils/helpers/inputGuard';
import { FieldError, Switch } from '../../../../components/display/inputs';
import { useDispatch, useSelector } from 'react-redux';
import { fetchGlobalConfigThunk, selectGlobalConfigState } from '../../../globalconfig/store';
import type { AppDispatch } from '../../../../store';
import { extractErrorMessage } from '../../../../utils/helpers/format';
import { SETTINGS_CONSTANTS } from '../../constants';
import { IDENTITY_PROVIDER_CONSTANTS as C } from './constants';
import { useSignInSettingsAccess } from './useSignInSettingsAccess';
import GoogleSetupHelp from './GoogleSetupHelp';

interface OIDCForm {
  enabled: boolean;
  googleClientID: string;
  egressAllowed: boolean;
  googleJwkJson: string;
}

const clientIdGuard = inputGuard(INPUT_LIMITS.GOOGLE_CLIENT_ID.MAX);
const keySetGuard = inputGuard(INPUT_LIMITS.KEY_SET.MAX, { multiline: true });

const EMPTY_FORM: OIDCForm = {
  enabled: false,
  googleClientID: '',
  egressAllowed: true,
  googleJwkJson: '',
};

const trimmed = (form: OIDCForm): OIDCForm => ({
  enabled: form.enabled,
  googleClientID: form.googleClientID.trim(),
  egressAllowed: form.egressAllowed,
  googleJwkJson: form.googleJwkJson.trim(),
});

interface OIDCErrors {
  clientId?: string;
  keys?: string;
}

// Mirrors the server's own check so the admin sees the problem before saving. The
// server still re-checks: this is convenience, not a trust boundary. The key set is
// checked only while its field shows, so no error is ever hidden.
function validate(form: OIDCForm, hasPinnedKeys: boolean): OIDCErrors {
  if (!form.enabled) return {};
  const errors: OIDCErrors = {};
  const clientId = form.googleClientID.trim();
  if (!clientId) errors.clientId = C.MESSAGES.CLIENT_ID_REQUIRED;
  else if (/\s/.test(clientId) || !clientId.endsWith(C.CLIENT_ID_SUFFIX))
    errors.clientId = C.MESSAGES.CLIENT_ID_FORMAT;
  if (form.egressAllowed) return errors;
  if (!form.googleJwkJson.trim()) {
    if (!hasPinnedKeys) errors.keys = C.MESSAGES.TRUST_SOURCE_REQUIRED;
    return errors;
  }
  try {
    JSON.parse(form.googleJwkJson);
  } catch {
    errors.keys = C.MESSAGES.JWK_INVALID;
  }
  return errors;
}

type UpdateField = <K extends keyof OIDCForm>(key: K, value: OIDCForm[K]) => void;

interface GoogleSignInFieldsProps {
  form: OIDCForm;
  errors: OIDCErrors;
  canEdit: boolean;
  deniedTooltip?: string;
  hasPinnedKeys: boolean;
  update: UpdateField;
}

const GoogleSignInFields: React.FC<GoogleSignInFieldsProps> = ({
  form,
  errors,
  canEdit,
  deniedTooltip,
  hasPinnedKeys,
  update,
}) => (
  <SettingsStack groups>
    <SettingsField label={C.LABELS.CLIENT_ID_LABEL}>
      <Input
        {...clientIdGuard.input}
        placeholder={C.LABELS.CLIENT_ID_PLACEHOLDER}
        value={canEdit || !form.googleClientID ? form.googleClientID : C.LABELS.CLIENT_ID_REDACTED}
        disabled={!canEdit}
        status={errors.clientId ? 'error' : undefined}
        onChange={(e) => update('googleClientID', clientIdGuard.normalize(e.target.value))}
      />
      <FieldError message={errors.clientId} />
    </SettingsField>

    <SettingsStack>
      <SettingsSubsectionHeader title={C.SETUP.KEYS_TITLE} />
      <SettingsToggle label={C.LABELS.EGRESS_LABEL} info={C.LABELS.EGRESS_HINT}>
        <Switch
          checked={form.egressAllowed}
          onChange={canEdit ? (v: boolean) => update('egressAllowed', v) : undefined}
          disabled={!canEdit}
          tooltip={deniedTooltip}
        />
      </SettingsToggle>

      {!form.egressAllowed ? (
        <SettingsField
          label={C.LABELS.JWK_LABEL}
          hint={
            <>
              {C.LABELS.JWK_SOURCE_HINT}{' '}
              <a href={C.LINKS.JWKS_URL} target="_blank" rel="noreferrer">
                {C.LINKS.JWKS_URL}
              </a>
              {C.LABELS.JWK_SOURCE_HINT_END}
              {hasPinnedKeys ? ` ${C.LABELS.JWK_KEEP_HINT}` : null}
            </>
          }
        >
          <Input.TextArea
            {...keySetGuard.input}
            placeholder={C.LABELS.JWK_PLACEHOLDER}
            value={form.googleJwkJson}
            disabled={!canEdit}
            rows={C.LAYOUT.JWK_ROWS}
            status={errors.keys ? 'error' : undefined}
            onChange={(e) => update('googleJwkJson', keySetGuard.normalize(e.target.value))}
          />
          <FieldError message={errors.keys} />
        </SettingsField>
      ) : null}
    </SettingsStack>
  </SettingsStack>
);

const OIDCSection: React.FC = memo(() => {
  const dispatch = useDispatch<AppDispatch>();
  const globalConfig = useSelector(selectGlobalConfigState);
  const { canEdit, deniedTooltip, bootstrapOnly } = useSignInSettingsAccess();
  const { message } = AntdApp.useApp();

  const [form, setForm] = useState<OIDCForm>(EMPTY_FORM);
  const [initial, setInitial] = useState<OIDCForm | null>(null);
  const [saving, setSaving] = useState(false);
  const hasPinnedKeys = Boolean(globalConfig?.data?.oidc?.googleJwkJson);

  const configData = globalConfig?.data;
  const [loadedFrom, setLoadedFrom] = useState(configData);
  // Loaded while rendering (React's derived-state pattern), so no effect re-renders the section.
  if (configData && (configData !== loadedFrom || !initial)) {
    const oidc = configData.oidc;
    const loaded: OIDCForm = {
      enabled: Boolean(oidc?.enabled),
      googleClientID: String(oidc?.googleClientID ?? ''),
      egressAllowed: oidc?.egressAllowed ?? EMPTY_FORM.egressAllowed,
      // The stored set goes stale, so it is never shown: the field only takes a new one.
      googleJwkJson: EMPTY_FORM.googleJwkJson,
    };
    setLoadedFrom(configData);
    setForm(loaded);
    setInitial(loaded);
  }

  useEffect(() => {
    dispatch(fetchGlobalConfigThunk());
  }, [dispatch]);

  const errors = useMemo(() => validate(form, hasPinnedKeys), [form, hasPinnedKeys]);
  const hasErrors = Boolean(errors.clientId || errors.keys);

  const hasChanges = useMemo(() => {
    if (!initial) return false;
    const a = trimmed(form);
    const b = trimmed(initial);
    return (
      a.enabled !== b.enabled ||
      a.googleClientID !== b.googleClientID ||
      a.egressAllowed !== b.egressAllowed ||
      a.googleJwkJson !== b.googleJwkJson
    );
  }, [form, initial]);

  const update = useCallback(<K extends keyof OIDCForm>(key: K, value: OIDCForm[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  }, []);

  const handleSave = useCallback(async () => {
    const payload = trimmed(form);
    // Left out, the key keeps the pinned set; an empty string would clear it.
    const { googleJwkJson, ...keepPinned } = payload;
    setSaving(true);
    try {
      const { path, method } = Endpoints.AUTH.OIDC.CONFIG;
      const data = googleJwkJson ? payload : keepPinned;
      await Client<unknown>(authApiClient, path, { method, data });
      message.success(C.MESSAGES.SAVE_SUCCESS);
      setInitial(payload);
      dispatch(fetchGlobalConfigThunk());
    } catch (err: unknown) {
      message.error(extractErrorMessage(err, C.MESSAGES.SAVE_FAILED));
    } finally {
      setSaving(false);
    }
  }, [form, dispatch, message]);

  const saveToolbarConfig: ToolbarConfig = useMemo(
    () => ({
      buttons: [
        {
          key: SETTINGS_CONSTANTS.TOOLBAR.SAVE_KEY,
          label: C.LABELS.SAVE_BUTTON,
          variant: 'primary',
          loading: saving,
          disabled: !hasChanges || hasErrors || !canEdit,
          tooltip: deniedTooltip,
          onClick: handleSave,
        },
      ],
    }),
    [saving, hasChanges, hasErrors, canEdit, deniedTooltip, handleSave],
  );

  return (
    <SettingsCard title={C.LABELS.CARD_TITLE} description={C.LABELS.CARD_DESCRIPTION}>
      <SettingsStack>
        {bootstrapOnly ? (
          <Alert type="info" showIcon title={C.LABELS.BOOTSTRAP_ONLY_NOTICE} />
        ) : null}
        {/* The setup box belongs to the switch that reveals it, so it sits a label gap under it. */}
        <div style={{ display: 'flex', flexDirection: 'column', gap: FORM_LABEL_GAP }}>
          <SettingsToggle label={C.LABELS.ENABLE_LABEL}>
            <Tooltip title={deniedTooltip}>
              <span style={canEdit ? {} : { display: 'inline-block', cursor: 'not-allowed' }}>
                <Switch
                  checked={form.enabled}
                  onChange={canEdit ? (v: boolean) => update('enabled', v) : undefined}
                  disabled={!canEdit}
                />
              </span>
            </Tooltip>
          </SettingsToggle>
          {form.enabled ? <GoogleSetupHelp /> : null}
        </div>

        {form.enabled ? (
          <GoogleSignInFields
            form={form}
            errors={errors}
            canEdit={canEdit}
            deniedTooltip={deniedTooltip}
            hasPinnedKeys={hasPinnedKeys}
            update={update}
          />
        ) : null}

        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <Toolbar config={saveToolbarConfig} />
        </div>
      </SettingsStack>
    </SettingsCard>
  );
});

OIDCSection.displayName = 'OIDCSection';

export default OIDCSection;
