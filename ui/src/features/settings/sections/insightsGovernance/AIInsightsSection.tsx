import React, { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import axios from 'axios';
import { App as AntdApp, Button, Input, Progress, Select, Space } from 'antd';
import { CloseCircleFilled, CopyOutlined } from '@ant-design/icons';
import { useDispatch, useSelector } from 'react-redux';
import SettingsCard from '../../components/SettingsCard';
import {
  SettingsDetails,
  SettingsStack,
  SettingsSubsectionHeader,
  SettingsToggle,
  type SettingsDetail,
} from '../../components/SettingsFields';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import { FieldError, Switch } from '../../../../components/display/inputs';
import type { ToolbarConfig } from '../../../../interfaces/layout/toolbar';
import type { ResourceDetailsResponse } from '../../../../interfaces/http';
import type { ExtendedAxiosError } from '../../../../api/client/normalize';
import { Client, exporterApiClient } from '../../../../api';
import {
  Endpoints,
  DEFAULT_COLORS,
  FONT_WEIGHT,
  FORM_LABEL_GAP,
  SPACING,
} from '../../../../constants';
import logger from '../../../../logging';
import type { AppDispatch } from '../../../../store';
import { fetchGlobalConfigThunk, selectGlobalConfigState } from '../../../globalconfig/store';
import {
  ACTION_PERMISSIONS,
  usePermission,
} from '../../../auth/hooks/permissions/permissionEngine';
import {
  apiErrorCode,
  INSIGHT_ERROR_CODES,
  INSIGHT_ERROR_MESSAGES,
  pullAnalyzerModel,
  useAnalyzerRuntime,
  validateAnalyzerModel,
  type AnalyzerRuntime,
  type ValidateModelResponse,
} from '../../../insights';
import { SETTINGS_CONSTANTS } from '../../constants';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';

const CONTROL_AI_PERMISSION = ACTION_PERMISSIONS.settings.controlAiInsights;

interface AiForm {
  enabled: boolean;
  model: string;
  autoAnalyze: boolean;
}

type ValidateError = Partial<ValidateModelResponse> & { code?: string };

interface ModelCheck {
  model: string;
  ok: boolean;
  text: string;
  code?: string;
  license?: string;
  warning?: string;
}

const CHECK_ERROR_TEXT: Record<string, string> = {
  model_lacks_tools: C.MESSAGES.MODEL_LACKS_TOOLS,
  [INSIGHT_ERROR_CODES.MODEL_NOT_INSTALLED]: C.MESSAGES.MODEL_NOT_INSTALLED,
  invalid_model_name: C.MESSAGES.INVALID_MODEL_NAME,
};

const checkErrorText = (code?: string): string =>
  (code && (CHECK_ERROR_TEXT[code] ?? INSIGHT_ERROR_MESSAGES[code])) || C.MESSAGES.CHECK_FAILED;

// The analyzer answers a failed check with the full ValidateModelResponse plus a code.
const validateErrorData = (error: unknown): ValidateError | undefined =>
  axios.isAxiosError<ResourceDetailsResponse<ValidateError>>(error)
    ? error.response?.data?.data
    : undefined;

type ModelOption = (typeof C.MODELS.OPTIONS)[number];

const aiFormChanged = (form: AiForm, initial: AiForm | null): boolean =>
  initial !== null &&
  (form.enabled !== initial.enabled ||
    form.model !== initial.model ||
    form.autoAnalyze !== initial.autoAnalyze);

// Ollama reports each layer from 0 and its last steps without totals: the bar only moves forward.
// Adjusted while rendering (React's derived-state pattern), so no effect re-renders the section.
const usePullProgress = (runtime: AnalyzerRuntime | null) => {
  const [peak, setPeak] = useState({ model: '', percent: 0 });
  const pull = runtime?.state === 'pulling' ? runtime.pull : undefined;
  const layerPercent = pull && pull.total > 0 ? Math.floor((pull.completed * 100) / pull.total) : 0;
  if (pull && (pull.model !== peak.model || layerPercent > peak.percent)) {
    const base = pull.model === peak.model ? peak.percent : 0;
    setPeak({ model: pull.model, percent: Math.max(base, layerPercent) });
  }
  return { pull, pullPercent: pull?.model === peak.model ? peak.percent : layerPercent };
};

const RuntimeStatus: React.FC<{ runtime: AnalyzerRuntime | null }> = ({ runtime }) => {
  const runtimeState = runtime?.state ?? 'unreachable';
  const unreachable = runtimeState === 'unreachable';
  const stateColor =
    runtimeState === 'ready' ? DEFAULT_COLORS.SUCCESS_TEXT : DEFAULT_COLORS.WARNING_TEXT;
  return (
    <>
      {unreachable ? (
        // Red can't be text on the dark page: the icon carries it.
        <CloseCircleFilled
          aria-hidden
          style={{ color: DEFAULT_COLORS.DANGER, marginRight: SPACING.S6 }}
        />
      ) : null}
      <span
        style={{
          fontWeight: FONT_WEIGHT.BOLD,
          color: unreachable ? DEFAULT_COLORS.TEXT_PRIMARY : stateColor,
        }}
      >
        {C.LABELS.RUNTIME_STATE_LABELS[runtimeState]}
      </span>
      {runtime?.reason ? (
        <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}> {runtime.reason}</span>
      ) : null}
    </>
  );
};

const runtimeDetailsOf = (
  runtime: AnalyzerRuntime | null,
  isLoading: boolean,
  activeModel: string | undefined,
): SettingsDetail[] =>
  isLoading
    ? []
    : [
        { label: C.LABELS.RUNTIME_STATUS_TITLE, value: <RuntimeStatus runtime={runtime} /> },
        ...(runtime
          ? [
              { label: C.LABELS.ACTIVE_MODEL_LABEL, value: activeModel },
              { label: C.LABELS.RUNTIME_MODE_TITLE, value: C.LABELS.MODE_LABELS[runtime.mode] },
            ]
          : []),
      ];

const modelDetailsOf = (selectedInfo: ModelOption | undefined): SettingsDetail[] =>
  selectedInfo
    ? [
        { label: C.LABELS.MODEL_DOWNLOAD_LABEL, value: selectedInfo.size },
        { label: C.LABELS.MODEL_NEEDS_LABEL, value: selectedInfo.needs },
        { label: C.LABELS.MODEL_LICENSE_LABEL, value: selectedInfo.license },
        {
          label: C.LABELS.MODEL_SOURCE_LABEL,
          value: (
            <a href={selectedInfo.source} target="_blank" rel="noreferrer">
              {selectedInfo.source.replace('https://', '')}
            </a>
          ),
        },
      ]
    : [];

interface RuntimeNotesProps {
  absent: boolean;
  isLoading: boolean;
  check: ModelCheck | null;
  researchLicensed: boolean;
  pull: AnalyzerRuntime['pull'];
  pullPercent: number;
  modelMissing: boolean;
  airGapped: boolean;
  onCopyCommand: (command: string) => void;
}

interface CommandHintProps {
  text: string;
  command: string;
  onCopy: (command: string) => void;
}

const CommandHint: React.FC<CommandHintProps> = ({ text, command, onCopy }) => (
  <div style={{ display: 'flex', flexDirection: 'column', gap: FORM_LABEL_GAP }}>
    <div style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{text}</div>
    <Space.Compact style={{ width: '100%' }}>
      <Input readOnly aria-label={text} value={command} />
      <Button
        icon={<CopyOutlined />}
        aria-label={`${C.LABELS.COPY_BUTTON} ${command}`}
        onClick={() => onCopy(command)}
      >
        {C.LABELS.COPY_BUTTON}
      </Button>
    </Space.Compact>
  </div>
);

// What the runtime and the last check need the admin to know, under the details.
const RuntimeNotes: React.FC<RuntimeNotesProps> = ({
  absent,
  isLoading,
  check,
  researchLicensed,
  pull,
  pullPercent,
  modelMissing,
  airGapped,
  onCopyCommand,
}) => (
  <>
    {absent && !isLoading ? (
      <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
        <CommandHint
          text={C.LABELS.CLI_HINT_TEXT}
          command={C.LABELS.CLI_HINT_COMMAND}
          onCopy={onCopyCommand}
        />
        <CommandHint
          text={C.LABELS.HELM_HINT_TEXT}
          command={C.LABELS.HELM_HINT_COMMAND}
          onCopy={onCopyCommand}
        />
      </div>
    ) : null}

    {check?.ok ? (
      <div style={{ color: DEFAULT_COLORS.SUCCESS, fontWeight: FONT_WEIGHT.BOLD }}>
        {check.text}
      </div>
    ) : (
      <FieldError message={check?.text} />
    )}
    {researchLicensed ? (
      <div style={{ color: DEFAULT_COLORS.WARNING_TEXT }}>{C.LABELS.LICENSE_WARNING}</div>
    ) : null}
    {pull ? (
      <div>
        <div style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{pull.model}</div>
        <Progress percent={pullPercent} status="normal" />
      </div>
    ) : null}
    {modelMissing && airGapped ? (
      <div style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{C.LABELS.AIR_GAPPED_HINT}</div>
    ) : null}
  </>
);

const AIInsightsSection: React.FC = memo(() => {
  const dispatch = useDispatch<AppDispatch>();
  const globalConfig = useSelector(selectGlobalConfigState);
  const canControlAiInsights = usePermission(
    CONTROL_AI_PERMISSION.scope,
    CONTROL_AI_PERMISSION.level,
    CONTROL_AI_PERMISSION.deny,
  );
  const { message } = AntdApp.useApp();
  const { runtime, isLoading, refresh: refreshRuntime } = useAnalyzerRuntime();

  const [initialAi, setInitialAi] = useState<AiForm | null>(null);
  const [form, setForm] = useState<AiForm>({
    enabled: false,
    model: C.MODELS.DEFAULT,
    autoAnalyze: false,
  });
  const [check, setCheck] = useState<ModelCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [saving, setSaving] = useState(false);
  // The model whose pull this page started, until that pull ends.
  const installRef = useRef<string | null>(null);

  // Re-seeds the form when a new config arrives, while rendering (React's derived-state pattern).
  const [seededFrom, setSeededFrom] = useState<unknown>(null);
  if (globalConfig?.data && globalConfig.data !== seededFrom) {
    setSeededFrom(globalConfig.data);
    const ai = globalConfig.data.ai;
    const next: AiForm = {
      enabled: Boolean(ai?.enabled),
      model: ai?.model?.trim() || C.MODELS.DEFAULT,
      autoAnalyze: Boolean(ai?.autoAnalyze),
    };
    setForm(next);
    setInitialAi(next);
  }

  const runtimeState = runtime?.state ?? 'unreachable';
  const ready = runtimeState === 'ready';
  const pulling = runtimeState === 'pulling';
  const modelValid = C.MODELS.NAME_PATTERN.test(form.model);
  const currentCheck = check?.model === form.model ? check : null;
  const researchLicensed =
    Boolean(currentCheck?.warning) ||
    C.MODELS.OPTIONS.some((o) => o.value === form.model && o.research);
  const modelMissing =
    canControlAiInsights &&
    modelValid &&
    (runtimeState === 'model_missing' ||
      currentCheck?.code === INSIGHT_ERROR_CODES.MODEL_NOT_INSTALLED);
  const airGapped = runtime?.autoPull === false;
  const modelHint = runtime?.mode === 'deep' ? C.LABELS.MODEL_HINT_DEEP : C.LABELS.MODEL_HINT;
  const { pull, pullPercent } = usePullProgress(runtime);

  const hasChanges = aiFormChanged(form, initialAi);

  const selectedInfo = C.MODELS.OPTIONS.find((o) => o.value === form.model);

  const modelOptions = useMemo(() => {
    // Selection only: the saved model still shows when it is not in the list.
    const values = new Set<string>(C.MODELS.OPTIONS.map((o) => o.value));
    values.add(form.model);
    return [...values].map((value) => {
      const license =
        (check?.model === value && check.license) ||
        C.MODELS.OPTIONS.find((o) => o.value === value)?.license;
      const size = C.MODELS.OPTIONS.find((o) => o.value === value)?.size;
      return { value, label: [value, license, size].filter(Boolean).join(' · ') };
    });
  }, [check, form.model]);

  const onModelChange = useCallback((model: string) => {
    setForm((prev) => ({ ...prev, model }));
  }, []);

  const copyCommand = useCallback(
    (command: string) => {
      globalThis.navigator.clipboard.writeText(command).then(
        () => message.success(C.MESSAGES.COPIED),
        () => message.error(C.MESSAGES.COPY_FAILED),
      );
    },
    [message],
  );

  const checkModel = useCallback(async () => {
    const { model } = form;
    setChecking(true);
    try {
      const res = await validateAnalyzerModel(model);
      const text = res.ok ? C.MESSAGES.MODEL_VALID : checkErrorText(res.reason);
      setCheck({
        model,
        ok: res.ok,
        text,
        code: res.reason,
        license: res.license,
        warning: res.warning,
      });
      if (res.ok) message.success(C.MESSAGES.MODEL_VALID);
    } catch (error: unknown) {
      const data = validateErrorData(error);
      setCheck({
        model,
        ok: false,
        text: checkErrorText(data?.code),
        code: data?.code,
        license: data?.license,
        warning: data?.warning,
      });
    } finally {
      setChecking(false);
    }
  }, [form, message]);

  const installModel = useCallback(async () => {
    setInstalling(true);
    try {
      await pullAnalyzerModel(form.model);
      setCheck(null);
      message.success(C.MESSAGES.PULL_STARTED);
      installRef.current = form.model;
      // Shows the pull at once, without waiting for the stream's next event.
      await refreshRuntime();
    } catch (error: unknown) {
      logger.error(C.MESSAGES.PULL_FAILED, error);
      const code = apiErrorCode(error);
      message.error((code && INSIGHT_ERROR_MESSAGES[code]) || C.MESSAGES.PULL_FAILED);
    } finally {
      setInstalling(false);
    }
  }, [form.model, message, refreshRuntime]);

  // Handles its own failure and returns nothing, so the effect below can call it too.
  const saveAi = useCallback(
    (ai: AiForm) => {
      setSaving(true);
      const { path, method } = Endpoints.GLOBALCONFIG.PATCH;
      Client<ResourceDetailsResponse<unknown>>(exporterApiClient, path, { method, data: { ai } })
        .then(() => {
          message.success(C.MESSAGES.SAVE_SUCCESS);
          setInitialAi(ai);
          dispatch(fetchGlobalConfigThunk());
          return refreshRuntime();
        })
        .finally(() => setSaving(false))
        .catch((error: unknown) => {
          logger.error(C.MESSAGES.SAVE_FAILED, error);
          // A 4xx names the invalid fields; network and 5xx keep the generic text.
          const meta = (error as ExtendedAxiosError).normalized;
          message.error(meta?.isClient ? meta.message : C.MESSAGES.SAVE_FAILED);
        });
    },
    [dispatch, message, refreshRuntime],
  );

  const save = useCallback(() => saveAi(form), [saveAi, form]);

  // The analyzer prunes a model that is neither saved nor the default, so the one this page
  // installed is saved once ready. A pull that ends any other way saves nothing.
  useEffect(() => {
    const model = installRef.current;
    if (!model || runtime?.state === 'pulling') return;
    installRef.current = null;
    if (runtime?.state === 'ready' && runtime.model === model && initialAi?.model !== model) {
      saveAi({ ...form, model });
    }
  }, [runtime, form, initialAi, saveAi]);

  const deniedTooltip = canControlAiInsights
    ? undefined
    : C.LABELS.CONTROL_AI_INSIGHTS_PERMISSION_DENIED;

  // Nothing to check when the picked model is the one already running, or it just checked fine.
  const selectedReady = currentCheck?.ok === true || (ready && runtime?.model === form.model);
  const canInstall = modelMissing && !airGapped;

  const modelToolbarConfig: ToolbarConfig = useMemo(
    () => ({
      buttons: [
        {
          key: 'check',
          label: C.LABELS.VALIDATE_BUTTON,
          variant: 'default',
          loading: checking,
          disabled: !modelValid || !canControlAiInsights || selectedReady || pulling,
          tooltip: deniedTooltip ?? (selectedReady ? C.LABELS.MODEL_READY_TOOLTIP : undefined),
          onClick: checkModel,
        },
        ...(canInstall
          ? [
              {
                key: 'install',
                label: C.LABELS.INSTALL_MODEL_BUTTON,
                variant: 'primary' as const,
                loading: installing,
                onClick: installModel,
              },
            ]
          : []),
      ],
    }),
    [
      checking,
      modelValid,
      canControlAiInsights,
      selectedReady,
      pulling,
      deniedTooltip,
      checkModel,
      canInstall,
      installing,
      installModel,
    ],
  );

  const saveToolbarConfig: ToolbarConfig = useMemo(
    () => ({
      buttons: [
        {
          key: SETTINGS_CONSTANTS.TOOLBAR.SAVE_KEY,
          label: C.LABELS.SAVE_BUTTON,
          variant: 'primary',
          loading: saving,
          disabled: !hasChanges || !modelValid || !canControlAiInsights || pulling,
          tooltip: deniedTooltip ?? (pulling ? C.LABELS.SAVE_PULLING_TOOLTIP : undefined),
          onClick: save,
        },
      ],
    }),
    [saving, hasChanges, modelValid, canControlAiInsights, pulling, deniedTooltip, save],
  );

  // Turning the analyzer on needs a ready runtime; turning it off never does.
  const enableBlocked = !form.enabled && !ready;
  const enableBlockedHint =
    runtimeState === 'model_missing' || runtimeState === 'pulling'
      ? C.LABELS.ENABLE_BLOCKED_HINT_MODEL
      : C.LABELS.ENABLE_BLOCKED_HINT;

  // A pull reports the model it downloads, while the analyzer still runs the saved one.
  const activeModel = pulling ? initialAi?.model : runtime?.model;
  // The runtime's state and the picked model's facts read as one list under the picker.
  const runtimeDetails = runtimeDetailsOf(runtime, isLoading, activeModel);
  const modelDetails = modelDetailsOf(selectedInfo);
  const modelRow: SettingsDetail = {
    label: C.LABELS.MODEL_LABEL,
    value: (
      <Select
        size="small"
        aria-label={C.LABELS.MODEL_LABEL}
        value={form.model}
        notFoundContent={C.LABELS.MODELS_EMPTY}
        options={modelOptions}
        onChange={onModelChange}
        allowClear={false}
        disabled={!canControlAiInsights || pulling}
        style={{ width: '100%' }}
      />
    ),
  };
  const details = [modelRow, ...runtimeDetails, ...modelDetails];

  return (
    <SettingsCard title={C.LABELS.AI_INSIGHTS_TITLE} description={C.LABELS.AI_INSIGHTS_DESCRIPTION}>
      <SettingsStack groups>
        <SettingsStack>
          <SettingsToggle
            label={C.LABELS.ENABLE_AI_LABEL}
            info={C.LABELS.ENABLE_AI_TOOLTIP}
            hint={enableBlocked && !isLoading ? enableBlockedHint : undefined}
          >
            <Switch
              checked={form.enabled}
              onChange={(enabled) => setForm((prev) => ({ ...prev, enabled }))}
              disabled={!canControlAiInsights || enableBlocked}
              tooltip={deniedTooltip}
            />
          </SettingsToggle>
          <SettingsToggle
            label={C.LABELS.AUTO_ANALYZE_LABEL}
            info={C.LABELS.AUTO_ANALYZE_TOOLTIP}
            hint={C.LABELS.AUTO_ANALYZE_HINT}
          >
            <Switch
              checked={form.autoAnalyze}
              onChange={(autoAnalyze) => setForm((prev) => ({ ...prev, autoAnalyze }))}
              disabled={!canControlAiInsights}
              tooltip={deniedTooltip}
            />
          </SettingsToggle>
        </SettingsStack>
        <SettingsStack>
          <SettingsSubsectionHeader
            title={C.LABELS.RUNTIME_SECTION_TITLE}
            description={modelHint}
          />
          <SettingsDetails items={details} />

          <RuntimeNotes
            absent={runtimeState === 'absent'}
            isLoading={isLoading}
            check={currentCheck}
            researchLicensed={researchLicensed}
            pull={pull}
            pullPercent={pullPercent}
            modelMissing={modelMissing}
            airGapped={airGapped}
            onCopyCommand={copyCommand}
          />
          <div style={{ display: 'flex', justifyContent: 'flex-start' }}>
            <Toolbar config={modelToolbarConfig} />
          </div>
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Toolbar config={saveToolbarConfig} />
          </div>
        </SettingsStack>
      </SettingsStack>
    </SettingsCard>
  );
});

AIInsightsSection.displayName = 'AIInsightsSection';

export default AIInsightsSection;
