import React, { memo, useCallback, useEffect, useMemo, useState } from 'react';
import { App as AntdApp, Button, Input, Select } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { DEFAULT_COLORS, FONT_SIZE, MONOSPACE_CLASS, RADIUS, SPACING } from '../../../../constants';
import { FieldError } from '../../../../components/display/inputs';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import type { ToolbarConfig } from '../../../../interfaces/layout/toolbar';
import {
  ACTION_PERMISSIONS,
  usePermission,
} from '../../../auth/hooks/permissions/permissionEngine';
import SettingsCard from '../../../settings/components/SettingsCard';
import {
  SettingsField,
  SettingsFieldLabel,
  SettingsHint,
  SettingsStack,
} from '../../../settings/components/SettingsFields';
import {
  fetchClusterNamespaces,
  fetchRegistryAccess,
  saveRegistrySecret,
} from '../../clients/images';
import { REGISTRY_TEXTS as R } from '../../constants/images';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { RegistryAccess, SecretRef } from '../../models/images';
import { copyWithToast, failureText, isSecretName } from '../../utils/images';

const EDIT = ACTION_PERMISSIONS.settings.editImageSettings;
const VIEW_APPLICATIONS = ACTION_PERMISSIONS.applications.view;
const VIEW_INSIGHTS = ACTION_PERMISSIONS.insights.view;
const READ_KEY = 'registry';

const commandsStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  padding: SPACING.MD,
  borderRadius: RADIUS.MD,
  border: `1px solid ${DEFAULT_COLORS.BORDER_DEFAULT}`,
  background: DEFAULT_COLORS.PAGE_BG,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
  fontSize: FONT_SIZE.SM,
  whiteSpace: 'pre-wrap',
  overflowWrap: 'anywhere',
};

// cluster/namespaces answers only callers who can read applications or insights.
const useNamespaces = (): { namespaces: string[]; failed: boolean } => {
  const canViewApplications = usePermission(VIEW_APPLICATIONS.scope, VIEW_APPLICATIONS.level);
  const canViewInsights = usePermission(VIEW_INSIGHTS.scope, VIEW_INSIGHTS.level);
  const canList = canViewApplications || canViewInsights;
  const [state, setState] = useState({ namespaces: [] as string[], failed: false });
  useEffect(() => {
    if (!canList) return;
    let canceled = false;
    fetchClusterNamespaces().then(
      (namespaces) => {
        if (!canceled) setState({ namespaces, failed: false });
      },
      () => {
        if (!canceled) setState({ namespaces: [], failed: true });
      },
    );
    return () => {
      canceled = true;
    };
  }, [canList]);
  return state;
};

// The commands a cluster admin runs to let Telark read this one Secret, ready to copy.
const GrantCommands: React.FC<{ access: RegistryAccess; secret: SecretRef }> = ({
  access,
  secret,
}) => {
  const { message } = AntdApp.useApp();
  const commands = R.COMMANDS(
    secret.namespace,
    secret.name,
    access.namespace,
    access.serviceAccount,
  );
  return (
    <SettingsField label={R.GRANT_LABEL}>
      <pre className={MONOSPACE_CLASS} style={commandsStyle}>
        {commands}
      </pre>
      <div>
        <Button
          icon={<CopyOutlined />}
          aria-label={R.COPY_LABEL}
          onClick={() => copyWithToast(message, commands, R.COPIED, R.COPY_FAILED)}
        >
          {R.COPY}
        </Button>
      </div>
    </SettingsField>
  );
};

// The reference form over a known access state: Save sets it, Clear removes it.
const RegistryAccessForm: React.FC<{ access: RegistryAccess; onSaved: () => void }> = ({
  access,
  onSaved,
}) => {
  const { message } = AntdApp.useApp();
  const canEdit = usePermission(EDIT.scope, EDIT.level, EDIT.deny);
  const { namespaces, failed } = useNamespaces();
  const saved = access.secret;
  // Unset until the first edit, so the form follows what the server holds.
  const [draft, setDraft] = useState<SecretRef | null>(null);
  const [saving, setSaving] = useState(false);
  const initial = { namespace: saved?.namespace ?? '', name: saved?.name ?? '' };
  const current = draft ?? initial;
  const nameInvalid = current.name !== '' && !isSecretName(current.name);
  const changed = current.namespace !== initial.namespace || current.name !== initial.name;
  const complete = current.namespace !== '' && current.name !== '' && !nameInvalid;

  const write = useCallback(
    (secret: SecretRef | null, done: string): void => {
      setSaving(true);
      saveRegistrySecret(secret)
        .then(() => {
          message.success(done);
          setDraft(null);
          onSaved();
        })
        .catch((error: unknown) => message.error(failureText(error, R.SAVE_FAILED)))
        .finally(() => setSaving(false));
    },
    [message, onSaved],
  );

  const readOnly = canEdit ? undefined : R.READ_ONLY;
  const actions: ToolbarConfig = {
    buttons: [
      {
        key: 'clear',
        label: R.CLEAR,
        disabled: !canEdit || !saved || saving,
        tooltip: readOnly,
        onClick: () => write(null, R.CLEARED),
      },
      {
        key: 'save',
        label: R.SAVE,
        variant: 'primary',
        loading: saving,
        disabled: !canEdit || !changed || !complete,
        tooltip: readOnly,
        onClick: () => write(current, R.SAVED),
      },
    ],
  };

  const options = useMemo(() => namespaces.map((ns) => ({ value: ns, label: ns })), [namespaces]);

  return (
    <>
      <SettingsField label={R.NAMESPACE_LABEL}>
        <Select
          showSearch
          aria-label={R.NAMESPACE_LABEL}
          value={current.namespace || undefined}
          options={options}
          placeholder={R.NAMESPACE_PLACEHOLDER}
          onChange={(namespace: string) => setDraft({ ...current, namespace })}
          disabled={!canEdit}
          style={{ width: '100%' }}
        />
        <FieldError message={failed ? R.NAMESPACES_LOAD_FAILED : undefined} />
      </SettingsField>
      <SettingsField label={R.NAME_LABEL}>
        <Input
          aria-label={R.NAME_LABEL}
          value={current.name}
          placeholder={R.NAME_PLACEHOLDER}
          onChange={(event) => setDraft({ ...current, name: event.target.value.trim() })}
          disabled={!canEdit}
        />
        <FieldError message={nameInvalid ? R.INVALID_NAME : undefined} />
      </SettingsField>
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Toolbar config={actions} />
      </div>
    </>
  );
};

// Settings > Images: the Secret the registry reader signs in with, by reference, and whether
// Telark may read it yet.
const RegistryAccessSection: React.FC = memo(() => {
  const {
    data: access,
    error,
    refresh,
  } = useKeyedRead(READ_KEY, fetchRegistryAccess, R.LOAD_FAILED);

  let body: React.ReactNode;
  if (error) {
    body = <FieldError message={error} />;
  } else if (access) {
    body = (
      <SettingsStack>
        {access.state === 'unset' ? (
          // Nothing to act on: the note waits behind the label's info icon.
          <SettingsFieldLabel label={R.ACCESS_LABEL} info={R.STATES.unset} />
        ) : (
          <SettingsField label={R.ACCESS_LABEL}>
            <SettingsHint>{R.STATES[access.state]}</SettingsHint>
          </SettingsField>
        )}
        <RegistryAccessForm access={access} onSaved={refresh} />
        {access.secret && access.state !== 'granted' ? (
          <GrantCommands access={access} secret={access.secret} />
        ) : null}
      </SettingsStack>
    );
  } else {
    body = null;
  }

  return (
    <SettingsCard title={R.TITLE} description={R.DESCRIPTION}>
      {body}
    </SettingsCard>
  );
});

RegistryAccessSection.displayName = 'RegistryAccessSection';

export default RegistryAccessSection;
