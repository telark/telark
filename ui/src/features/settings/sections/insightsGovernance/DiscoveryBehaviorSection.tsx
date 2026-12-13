import React, { memo, useCallback, useEffect, useMemo, useState } from 'react';
import { Select, Tooltip, App as AntdApp } from 'antd';
import SettingsCard from '../../components/SettingsCard';
import { SettingsField, SettingsStack } from '../../components/SettingsFields';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import type { ToolbarConfig } from '../../../../interfaces/layout/toolbar';
import { Client, discoveryApiClient, exporterApiClient } from '../../../../api';
import { DEFAULT_COLORS, Endpoints, FONT_WEIGHT } from '../../../../constants';
import type { ResourceDetailsResponse } from '../../../../interfaces/http';
import { useDispatch, useSelector } from 'react-redux';
import { fetchGlobalConfigThunk, selectGlobalConfigState } from '../../../globalconfig/store';
import type { AppDispatch, RootState } from '../../../../store';
import { SETTINGS_CONSTANTS } from '../../constants';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import { pluralize } from '../../../../utils/helpers/format';
import { compareCodeUnits } from '../../../../utils/layout/sort';
import {
  ACTION_PERMISSIONS,
  usePermission,
} from '../../../auth/hooks/permissions/permissionEngine';

const EDIT_DISCOVERY_PERMISSION = ACTION_PERMISSIONS.settings.editDiscoveryConfig;
const VIEW_APPLICATIONS_PERMISSION = ACTION_PERMISSIONS.applications.view;
const VIEW_INSIGHTS_PERMISSION = ACTION_PERMISSIONS.insights.view;

// How many applications, by primary namespace, the unsaved exclusions would hide or bring back.
const namespacesImpact = (
  savedValue: string[] | undefined,
  current: string[],
  applications: RootState['applications']['applications'],
) => {
  const saved = Array.isArray(savedValue) ? savedValue : [];
  const currentSet = new Set(current);
  if (saved.length === current.length && saved.every((ns) => currentSet.has(ns))) return null;
  const savedSet = new Set(saved);
  // An application without a namespace yields undefined, which neither set holds.
  const primaries = applications.map((app) => app.namespaces?.items?.[0]?.name);
  const hidden = primaries.filter((ns) => currentSet.has(ns) && !savedSet.has(ns)).length;
  const revealed = primaries.filter((ns) => savedSet.has(ns) && !currentSet.has(ns)).length;
  return hidden === 0 && revealed === 0 ? null : { hidden, revealed };
};

const DiscoveryBehaviorSection: React.FC = memo(() => {
  const dispatch = useDispatch<AppDispatch>();
  const globalConfig = useSelector(selectGlobalConfigState);
  const applications = useSelector((s: RootState) => s.applications.applications);
  // The save always sends excludedNamespaces, so this deny rule refuses the whole section.
  const canEditDiscoveryConfig = usePermission(
    EDIT_DISCOVERY_PERMISSION.scope,
    EDIT_DISCOVERY_PERMISSION.level,
    EDIT_DISCOVERY_PERMISSION.deny,
  );
  const canViewApplications = usePermission(
    VIEW_APPLICATIONS_PERMISSION.scope,
    VIEW_APPLICATIONS_PERMISSION.level,
  );
  const canViewInsights = usePermission(
    VIEW_INSIGHTS_PERMISSION.scope,
    VIEW_INSIGHTS_PERMISSION.level,
  );
  // cluster/namespaces answers only callers who can read applications or insights.
  const canListNamespaces = canViewApplications || canViewInsights;
  const { message } = AntdApp.useApp();

  const [initialExcluded, setInitialExcluded] = useState<string[] | null>(null);
  const [namespacesOptions, setNamespacesOptions] = useState<string[]>([]);
  const [excludedNamespaces, setExcludedNamespaces] = useState<string[]>([]);
  const [savingDiscoveryBehavior, setSavingDiscoveryBehavior] = useState(false);

  useEffect(() => {
    if (!globalConfig?.data) return;
    const cfg = globalConfig.data;
    const savedExcluded = Array.isArray(cfg?.excludedNamespaces) ? cfg.excludedNamespaces : [];
    setExcludedNamespaces(savedExcluded);
    setInitialExcluded([...savedExcluded].sort(compareCodeUnits));
  }, [globalConfig?.data]);

  const discoveryHasChanges = useMemo(() => {
    if (!initialExcluded) return false;
    const current = [...(excludedNamespaces || [])].sort(compareCodeUnits);
    if (current.length !== initialExcluded.length) return true;
    for (let i = 0; i < current.length; i++) {
      if (current[i] !== initialExcluded[i]) return true;
    }
    return false;
  }, [excludedNamespaces, initialExcluded]);

  useEffect(() => {
    if (!canListNamespaces) return;
    // A cleaned-up run (a dev double mount, a page left) sets nothing and shows no toast.
    let canceled = false;
    const { path, method } = Endpoints.NAMESPACES.GET;
    Client<ResourceDetailsResponse<string[]>>(discoveryApiClient, path, { method }).then(
      (res) => {
        if (!canceled) setNamespacesOptions((res?.data ?? []).filter(Boolean));
      },
      () => {
        if (!canceled) message.error(C.MESSAGES.NAMESPACES_LOAD_FAILED);
      },
    );
    return () => {
      canceled = true;
    };
  }, [canListNamespaces, message]);

  const saveDiscoveryAndBehavior = useCallback(async () => {
    setSavingDiscoveryBehavior(true);
    try {
      const { path, method } = Endpoints.GLOBALCONFIG.PATCH;
      await Client<ResourceDetailsResponse<unknown>>(exporterApiClient, path, {
        method,
        data: { excludedNamespaces },
      });
      message.success(C.MESSAGES.SAVE_SUCCESS);
      setInitialExcluded([...(excludedNamespaces || [])].sort(compareCodeUnits));
      dispatch(fetchGlobalConfigThunk());
    } catch {
      message.error(C.MESSAGES.SAVE_FAILED);
    } finally {
      setSavingDiscoveryBehavior(false);
    }
  }, [dispatch, excludedNamespaces, message]);

  const namespacesImpactPreview = useMemo(
    () =>
      namespacesImpact(globalConfig?.data?.excludedNamespaces, excludedNamespaces, applications),
    [applications, excludedNamespaces, globalConfig?.data?.excludedNamespaces],
  );

  const maxNamespaceTagPlaceholder = useCallback((omitted: Array<{ value?: unknown }>) => {
    const hidden = omitted
      .map((v) => v.value)
      .filter((v): v is string => typeof v === 'string' && v !== '');
    if (hidden.length === 0) return null;
    return (
      <Tooltip title={hidden.join(', ')}>
        <span className="ant-select-selection-item">
          <span className="ant-select-selection-item-content">+{hidden.length}</span>
        </span>
      </Tooltip>
    );
  }, []);

  const saveToolbarConfig: ToolbarConfig = useMemo(
    () => ({
      buttons: [
        {
          key: SETTINGS_CONSTANTS.TOOLBAR.SAVE_KEY,
          label: C.LABELS.SAVE_BUTTON,
          variant: 'primary',
          loading: savingDiscoveryBehavior,
          disabled: !discoveryHasChanges || !canEditDiscoveryConfig,
          tooltip: canEditDiscoveryConfig
            ? undefined
            : C.LABELS.EDIT_DISCOVERY_CONFIG_PERMISSION_DENIED,
          onClick: saveDiscoveryAndBehavior,
        },
      ],
    }),
    [
      savingDiscoveryBehavior,
      discoveryHasChanges,
      canEditDiscoveryConfig,
      saveDiscoveryAndBehavior,
    ],
  );

  return (
    <SettingsCard
      title={C.LABELS.DISCOVERY_SCOPE_TITLE}
      description={C.LABELS.DISCOVERY_SCOPE_DESCRIPTION}
    >
      <SettingsStack>
        <SettingsField label={C.LABELS.NAMESPACES_TITLE}>
          <Select
            mode="multiple"
            value={excludedNamespaces}
            onChange={(vals) => setExcludedNamespaces(vals)}
            options={namespacesOptions.map((n) => ({ value: n, label: n }))}
            notFoundContent={C.LABELS.NAMESPACES_EMPTY}
            placeholder={C.LABELS.NAMESPACES_SELECTOR_PLACEHOLDER}
            style={{ width: '100%' }}
            maxTagCount={5}
            maxTagPlaceholder={maxNamespaceTagPlaceholder}
            disabled={!canEditDiscoveryConfig}
          />
          {namespacesImpactPreview ? (
            <div
              style={{
                fontSize: SETTINGS_CONSTANTS.CONTENT.HINT_FONT_SIZE,
                fontWeight: FONT_WEIGHT.BOLD,
                color: DEFAULT_COLORS.TEXT_MUTED,
              }}
            >
              {namespacesImpactPreview.hidden > 0 ? (
                <span>
                  {pluralize(namespacesImpactPreview.hidden, C.LABELS.NAMESPACES_IMPACT_NOUN)}{' '}
                  {C.LABELS.NAMESPACES_IMPACT_HIDDEN}
                </span>
              ) : null}
              {namespacesImpactPreview.hidden > 0 && namespacesImpactPreview.revealed > 0 ? (
                <span style={{ fontWeight: FONT_WEIGHT.SEMIBOLD }}> · </span>
              ) : null}
              {namespacesImpactPreview.revealed > 0 ? (
                <span>
                  {pluralize(namespacesImpactPreview.revealed, C.LABELS.NAMESPACES_IMPACT_NOUN)}{' '}
                  {C.LABELS.NAMESPACES_IMPACT_REVEALED}
                </span>
              ) : null}
            </div>
          ) : null}
        </SettingsField>
        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <Toolbar config={saveToolbarConfig} />
        </div>
      </SettingsStack>
    </SettingsCard>
  );
});

DiscoveryBehaviorSection.displayName = 'DiscoveryBehaviorSection';

export default DiscoveryBehaviorSection;
