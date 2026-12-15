import React, { memo, useState } from 'react';
import { App as AntdApp, Select } from 'antd';
import { WarningOutlined } from '@ant-design/icons';
import { useDispatch, useSelector } from 'react-redux';
import { DEFAULT_COLORS, SPACING } from '../../../../constants';
import { DateAndAge } from '../../../../components/display/details';
import { FieldError, Switch } from '../../../../components/display/inputs';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import type { AppDispatch } from '../../../../store';
import {
  ACTION_PERMISSIONS,
  usePermission,
} from '../../../auth/hooks/permissions/permissionEngine';
import {
  fetchGlobalConfigThunk,
  selectGlobalConfigState,
} from '../../../globalconfig/store/globalConfigSlice';
import SettingsCard from '../../../settings/components/SettingsCard';
import {
  SettingsField,
  SettingsHint,
  SettingsStack,
  SettingsToggle,
} from '../../../settings/components/SettingsFields';
import CommandHint from '../../../settings/sections/insightsGovernance/CommandHint';
import { INSIGHTS_GOVERNANCE_CONSTANTS } from '../../../settings/sections/insightsGovernance/constants';
import { fetchImageInventory } from '../../clients/images';
import { saveScanning } from '../../clients/scan';
import { SCAN_CONFIG, SCAN_TEXTS } from '../../constants/scan';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ScanMeta, ScanningSettings, ScanningStatus } from '../../models/scan';
import { copyWithToast, failureText, isoFromUnix } from '../../utils/images';
import { databaseFailure, scanningChanged, skipError } from '../../utils/scan';

const T = SCAN_TEXTS.SETTINGS;
const COPY = INSIGHTS_GOVERNANCE_CONSTANTS.MESSAGES;
const EDIT = ACTION_PERMISSIONS.settings.editImageSettings;

const readStatus = async (): Promise<ScanningStatus | null> => {
  const read = await fetchImageInventory('');
  return read.kind === 'inventory' ? (read.inventory.scanning ?? null) : null;
};

const StatusLine: React.FC<{ database: ScanMeta }> = ({ database }) => {
  const failure = databaseFailure(database);
  return (
    <SettingsField label={T.STATUS}>
      <SettingsHint>
        {T.STATUS_LINE(database.versions)},{' '}
        {database.dbUpdatedAt ? (
          <>
            {SCAN_TEXTS.DB_AT.toLowerCase()} <DateAndAge date={isoFromUnix(database.dbUpdatedAt)} />
          </>
        ) : (
          T.NO_DATABASE
        )}
      </SettingsHint>
      {failure ? (
        <SettingsHint>
          <span style={{ display: 'flex', gap: SPACING.SM, color: DEFAULT_COLORS.TEXT_SECONDARY }}>
            <WarningOutlined aria-hidden style={{ color: DEFAULT_COLORS.WARNING_TEXT }} />
            {failure}
          </span>
        </SettingsHint>
      ) : null}
    </SettingsField>
  );
};

// A stored interval outside the presets stays listed, or the select would show a bare number.
const hourOptions = (current: number) =>
  [...new Set<number>([...SCAN_CONFIG.RESCAN_HOURS, current])]
    .sort((a, b) => a - b)
    .map((hours) => ({ value: hours, label: T.HOURS(hours) }));

const cleanHosts = (hosts: string[]): string[] => [
  ...new Set(hosts.map((host) => host.trim().toLowerCase()).filter(Boolean)),
];

const ScanningForm: React.FC<{ saved: ScanningSettings; database?: ScanMeta }> = ({
  saved,
  database,
}) => {
  const { message } = AntdApp.useApp();
  const dispatch = useDispatch<AppDispatch>();
  const canEdit = usePermission(EDIT.scope, EDIT.level, EDIT.deny);
  // Unset until the first edit, so the form follows what the server holds.
  const [draft, setDraft] = useState<ScanningSettings | null>(null);
  const [saving, setSaving] = useState(false);
  const form = draft ?? saved;
  const invalid = form.enabled ? skipError(form.skipRegistries) : undefined;
  const readOnly = canEdit ? undefined : T.READ_ONLY;

  const save = (): void => {
    setSaving(true);
    // Off hides the other two, so only the switch is sent and they keep their stored values.
    saveScanning(form.enabled ? form : { enabled: false })
      .then(async () => {
        message.success(T.SAVED);
        await dispatch(fetchGlobalConfigThunk());
        setDraft(null);
      })
      .catch((error: unknown) => message.error(failureText(error, T.SAVE_FAILED)))
      .finally(() => setSaving(false));
  };

  return (
    <SettingsStack>
      {database ? <StatusLine database={database} /> : null}
      <SettingsToggle label={T.ENABLED} hint={T.ENABLED_HINT}>
        <Switch
          aria-label={T.ENABLED}
          checked={form.enabled}
          onChange={(enabled) => setDraft({ ...form, enabled })}
          disabled={!canEdit}
          tooltip={readOnly}
        />
      </SettingsToggle>
      {form.enabled ? (
        <>
          <SettingsField label={T.INTERVAL}>
            <Select
              aria-label={T.INTERVAL}
              value={form.rescanIntervalHours}
              onChange={(rescanIntervalHours: number) => setDraft({ ...form, rescanIntervalHours })}
              options={hourOptions(saved.rescanIntervalHours)}
              disabled={!canEdit}
            />
          </SettingsField>
          <SettingsField label={T.SKIP} hint={T.SKIP_HINT}>
            <Select
              mode="tags"
              open={false}
              suffixIcon={null}
              aria-label={T.SKIP}
              placeholder={T.SKIP_PLACEHOLDER}
              value={form.skipRegistries}
              onChange={(hosts: string[]) =>
                setDraft({ ...form, skipRegistries: cleanHosts(hosts) })
              }
              disabled={!canEdit}
            />
            <FieldError message={invalid} />
          </SettingsField>
        </>
      ) : null}
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Toolbar
          config={{
            buttons: [
              {
                key: 'save',
                label: T.SAVE,
                variant: 'primary',
                loading: saving,
                disabled: !canEdit || !scanningChanged(form, saved) || invalid !== undefined,
                tooltip: readOnly,
                onClick: save,
              },
            ],
          }}
        />
      </div>
    </SettingsStack>
  );
};

// Settings, Images: whether the running images are scanned, how often and which registries not.
const ScanningSection: React.FC = memo(() => {
  const { message } = AntdApp.useApp();
  const { data, error } = useKeyedRead('scanning', readStatus, T.TITLE);
  const config = useSelector(selectGlobalConfigState);
  const failure = error ?? (config.data ? null : config.error);
  let body: React.ReactNode = null;
  if (failure) {
    body = <FieldError message={failure} />;
  } else if (data?.available && config.data) {
    const scanning = config.data.images?.scanning;
    body = (
      <ScanningForm
        // The stored values, or the defaults the server applies to the ones it doesn't hold.
        saved={{
          enabled: scanning?.enabled ?? true,
          rescanIntervalHours: scanning?.rescanIntervalHours ?? SCAN_CONFIG.DEFAULT_RESCAN_HOURS,
          skipRegistries: scanning?.skipRegistries ?? [],
        }}
        database={data.database}
      />
    );
  } else if (data && !data.available) {
    body = (
      <CommandHint
        text={T.INSTALL}
        cli={T.CLI}
        helm={T.HELM}
        onCopy={(command) => copyWithToast(message, command, COPY.COPIED, COPY.COPY_FAILED)}
      />
    );
  }
  return (
    <SettingsCard title={T.TITLE} description={T.DESCRIPTION}>
      {body}
    </SettingsCard>
  );
});

ScanningSection.displayName = 'ScanningSection';

export default ScanningSection;
