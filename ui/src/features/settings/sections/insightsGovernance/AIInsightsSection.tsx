import React, { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import axios from 'axios';
import { App as AntdApp, Progress, Select, Tag } from 'antd';
import { useDispatch, useSelector } from 'react-redux';
import SettingsCard from '../../components/SettingsCard';
import { FancySpinner } from '../../../../components/animation';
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
  STATUS_COLORS,
  getPillColor,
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
  useAnalyzerModels,
  useAnalyzerRuntime,
  useAnalyzerStatus,
  validateAnalyzerModel,
  type AnalyzerModel,
  type AnalyzerRuntime,
  type ValidateModelResponse,
} from '../../../insights';
import { SETTINGS_CONSTANTS } from '../../constants';
import CommandHint from './CommandHint';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import {
  InstallConfirm,
  ModelFitNotes,
  buildModelOptions,
  fitNote,
  installBlocked,
  modelDetailsOf,
  renderModelOption,
} from './ModelPicker';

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

// The catalog's own warning shows with the model's facts: only a model outside it needs the check's.
const checkWarningOf = (model: AnalyzerModel | undefined, check: ModelCheck | null) =>
  model ? undefined : check?.warning;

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
  return (
    <>
      <Tag color={getPillColor(STATUS_COLORS.ANALYZER_RUNTIME[runtimeState])}>
        {C.LABELS.RUNTIME_STATE_LABELS[runtimeState]}
      </Tag>
      {runtime?.reason ? (
        <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>
          {' '}
          {C.LABELS.RUNTIME_REASONS[runtime.reason] ?? runtime.reason}
        </span>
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

interface RuntimeNotesProps {
  check: ModelCheck | null;
  licenseWarning?: string;
  pull: AnalyzerRuntime['pull'];
  pullPercent: number;
  modelMissing: boolean;
  airGapped: boolean;
}

// What the runtime and the last check need the admin to know, under the details.
const RuntimeNotes: React.FC<RuntimeNotesProps> = ({
  check,
  licenseWarning,
  pull,
  pullPercent,
  modelMissing,
  airGapped,
}) => (
  <>
    {check?.ok ? (
      <div style={{ color: DEFAULT_COLORS.SUCCESS, fontWeight: FONT_WEIGHT.BOLD }}>
        {check.text}
      </div>
    ) : (
      <FieldError message={check?.text} />
    )}
    <FieldError warning message={licenseWarning} />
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

// Copies a command hint's command and says whether the browser allowed it.
const useCopyCommand = () => {
  const { message } = AntdApp.useApp();
  return useCallback(
    (command: string) => {
      globalThis.navigator.clipboard.writeText(command).then(
        () => message.success(C.MESSAGES.COPIED),
        () => message.error(C.MESSAGES.COPY_FAILED),
      );
    },
    [message],
  );
};

const AIInsightsSettings: React.FC = memo(() => {
  const dispatch = useDispatch<AppDispatch>();
  const globalConfig = useSelector(selectGlobalConfigState);
  const canControlAiInsights = usePermission(
    CONTROL_AI_PERMISSION.scope,
    CONTROL_AI_PERMISSION.level,
    CONTROL_AI_PERMISSION.deny,
  );
  const { message } = AntdApp.useApp();
  const { runtime, isLoading, refresh: refreshRuntime } = useAnalyzerRuntime();
  const catalog = useAnalyzerModels(`${runtime?.state}/${runtime?.model}`);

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
  const [confirmInstallOpen, setConfirmInstallOpen] = useState(false);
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
  const selectedInfo = catalog?.models.find((m) => m.tag === form.model);
  const modelMissing =
    canControlAiInsights &&
    modelValid &&
    (runtimeState === 'model_missing' ||
      currentCheck?.code === INSIGHT_ERROR_CODES.MODEL_NOT_INSTALLED);
  const airGapped = runtime?.autoPull === false;
  const modelHint = runtime?.mode === 'deep' ? C.LABELS.MODEL_HINT_DEEP : C.LABELS.MODEL_HINT;
  const { pull, pullPercent } = usePullProgress(runtime);

  const hasChanges = aiFormChanged(form, initialAi);

  const modelOptions = useMemo(() => buildModelOptions(catalog, form.model), [catalog, form.model]);

  const onModelChange = useCallback((model: string) => {
    setForm((prev) => ({ ...prev, model }));
  }, []);

  const copyCommand = useCopyCommand();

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
  const blocked = installBlocked(selectedInfo);
  // A model far beyond the runtime's memory installs only after the admin confirms it.
  const onInstallClick = useCallback(() => {
    if (selectedInfo?.fit === 'needs_memory') setConfirmInstallOpen(true);
    else void installModel();
  }, [selectedInfo, installModel]);
  const confirmInstall = useCallback(async () => {
    setConfirmInstallOpen(false);
    await installModel();
  }, [installModel]);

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
                disabled: blocked,
                tooltip: fitNote(selectedInfo),
                onClick: onInstallClick,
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
      blocked,
      selectedInfo,
      onInstallClick,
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
        optionRender={renderModelOption}
        listHeight={C.MODELS.LIST_HEIGHT}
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
        {/* Installing comes first: the runtime settings below do nothing without it. */}
        {runtimeState === 'absent' && !isLoading ? (
          <CommandHint
            text={C.LABELS.CLI_HINT_TEXT}
            cli={C.LABELS.CLI_HINT_COMMAND}
            helm={C.LABELS.HELM_HINT_COMMAND}
            onCopy={copyCommand}
          />
        ) : null}
        <SettingsStack>
          <SettingsSubsectionHeader
            title={C.LABELS.RUNTIME_SECTION_TITLE}
            description={modelHint}
          />
          <SettingsDetails items={details} />

          <RuntimeNotes
            check={currentCheck}
            licenseWarning={checkWarningOf(selectedInfo, currentCheck)}
            pull={pull}
            pullPercent={pullPercent}
            modelMissing={modelMissing}
            airGapped={airGapped}
          />
          <ModelFitNotes
            absent={runtimeState === 'absent'}
            model={selectedInfo}
            catalog={catalog}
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
      <InstallConfirm
        open={confirmInstallOpen}
        model={selectedInfo}
        onClose={() => setConfirmInstallOpen(false)}
        onConfirm={confirmInstall}
      />
    </SettingsCard>
  );
});

AIInsightsSettings.displayName = 'AIInsightsSettings';

// Without the analyzer nothing here can be turned on, so the card says how to install it.
const NotInstalledCard: React.FC = () => {
  const copyCommand = useCopyCommand();
  return (
    <SettingsCard title={C.LABELS.AI_INSIGHTS_TITLE} description={C.LABELS.AI_INSIGHTS_DESCRIPTION}>
      <SettingsStack>
        <SettingsSubsectionHeader
          title={C.LABELS.NOT_INSTALLED_TITLE}
          description={C.LABELS.NOT_INSTALLED_HINT}
        />
        <CommandHint
          text={C.LABELS.NOT_INSTALLED_COMMAND_TEXT}
          cli={C.LABELS.CLI_HINT_COMMAND}
          helm={C.LABELS.NOT_INSTALLED_HELM_COMMAND}
          onCopy={copyCommand}
        />
      </SettingsStack>
    </SettingsCard>
  );
};

const AIInsightsSection: React.FC = memo(() => {
  const { installed } = useAnalyzerStatus();
  // Waits for the answer: mounting the settings first would open their stream only to drop it.
  if (installed === undefined) {
    return (
      <SettingsCard
        title={C.LABELS.AI_INSIGHTS_TITLE}
        description={C.LABELS.AI_INSIGHTS_DESCRIPTION}
      >
        <FancySpinner showLabel={false} size={24} />
      </SettingsCard>
    );
  }
  return installed ? <AIInsightsSettings /> : <NotInstalledCard />;
});

AIInsightsSection.displayName = 'AIInsightsSection';

export default AIInsightsSection;
