import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { BUTTON_TEXTS, Endpoints } from '../../../../constants';
import {
  clickButton,
  findDialog,
  mockEndpoint,
  mockServerError,
  pickSelectOption,
  renderApp,
  type StoreSeed,
} from '../../../../test';
import { buildModel, buildModels, buildRuntime } from '../../../../test/factories/insights';
import { mockAnalyzerNotInstalled, seedGlobalConfig } from '../../../../test/helpers/featureApi';
import { mockInsightsApi, pushInsightEvent } from '../../../../test/helpers/insightsApi';
import {
  INSIGHT_ERROR_MESSAGES,
  INSIGHT_EVENTS,
  type AnalyzerModels,
  type AnalyzerRuntime,
} from '../../../insights';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import AIInsightsSection from './AIInsightsSection';

const MODEL = 'qwen3:4b-instruct';
const { LABELS, MESSAGES } = C;
// The command the block shows, whitespace collapsed as toHaveTextContent reads it.
const shown = (block: HTMLElement) => within(block).getByRole('tabpanel');
const flat = (command: string) => command.split(/\s+/).join(' ');

const configSeed = (model: string): StoreSeed =>
  seedGlobalConfig({ ai: { enabled: false, model, autoAnalyze: false } });

const renderSection = (
  runtime: AnalyzerRuntime,
  seed: StoreSeed = configSeed(MODEL),
  models: AnalyzerModels = buildModels(),
) => {
  const api = mockInsightsApi({ runtime, models });
  const runtimeReads = mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME, {
    data: runtime as never,
  });
  return { ...renderApp(<AIInsightsSection />, { seed }), ...api, runtimeReads };
};

const pullEvent = (completed: number, total: number) => ({ model: MODEL, completed, total });

describe('AI insights runtime', () => {
  it('shows an unreachable runtime without its model facts', async () => {
    mockInsightsApi();
    mockServerError('analyzer', Endpoints.INSIGHTS.RUNTIME);
    renderApp(<AIInsightsSection />, { seed: configSeed(MODEL) });

    expect(await screen.findByText(LABELS.RUNTIME_STATE_LABELS.unreachable)).toBeInTheDocument();
    expect(screen.queryByText(LABELS.ACTIVE_MODEL_LABEL)).not.toBeInTheDocument();
  });

  it('says the analyzer must be installed instead of offering to turn Insights on', async () => {
    mockInsightsApi();
    mockAnalyzerNotInstalled();
    const { user } = renderApp(<AIInsightsSection />, { seed: configSeed(MODEL) });

    expect(await screen.findByText(LABELS.NOT_INSTALLED_TITLE)).toBeInTheDocument();
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
    const block = screen.getByRole('group', { name: LABELS.NOT_INSTALLED_COMMAND_TEXT });
    expect(shown(block)).toHaveTextContent(flat(LABELS.CLI_HINT_COMMAND));

    await user.click(within(block).getByRole('tab', { name: LABELS.COMMAND_TABS.HELM }));

    expect(shown(block)).toHaveTextContent(flat(LABELS.NOT_INSTALLED_HELM_COMMAND));
  });

  it('explains how to install a missing runtime, with the telark CLI first', async () => {
    const { user } = renderSection(buildRuntime({ state: 'absent', reason: 'no ollama' }));

    expect(await screen.findByText(LABELS.RUNTIME_STATE_LABELS.absent)).toBeInTheDocument();
    expect(screen.getByText('no ollama')).toBeInTheDocument();
    const block = screen.getByRole('group', { name: LABELS.CLI_HINT_TEXT });
    expect(shown(block)).toHaveTextContent(flat(LABELS.CLI_HINT_COMMAND));

    await user.click(within(block).getByRole('tab', { name: LABELS.COMMAND_TABS.HELM }));

    expect(shown(block)).toHaveTextContent(flat(LABELS.HELM_HINT_COMMAND));
    expect(shown(block)).not.toHaveTextContent(flat(LABELS.CLI_HINT_COMMAND));
  });

  it.each([
    [LABELS.COMMAND_TABS.CLI, LABELS.CLI_HINT_COMMAND],
    [LABELS.COMMAND_TABS.HELM, LABELS.HELM_HINT_COMMAND],
  ])('copies the command on the %s tab', async (tab, command) => {
    const { user } = renderSection(buildRuntime({ state: 'absent' }));
    const block = await screen.findByRole('group', { name: LABELS.CLI_HINT_TEXT });

    await user.click(within(block).getByRole('tab', { name: tab }));
    await clickButton(user, `${LABELS.COPY_BUTTON} ${tab}`);

    expect(await screen.findByText(MESSAGES.COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(command);
  });

  it('says when the browser refuses the copy', async () => {
    const { user } = renderSection(buildRuntime({ state: 'absent' }));
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValueOnce(new Error('denied'));

    await clickButton(user, `${LABELS.COPY_BUTTON} ${LABELS.COMMAND_TABS.CLI}`);

    expect(await screen.findByText(MESSAGES.COPY_FAILED)).toBeInTheDocument();
  });

  it.each<[string, boolean, () => HTMLElement | null]>([
    [
      'offers to install the model',
      true,
      () => screen.queryByRole('button', { name: new RegExp(LABELS.INSTALL_MODEL_BUTTON) }),
    ],
    [
      'says an air-gapped runtime needs the model',
      false,
      () => screen.queryByText(LABELS.AIR_GAPPED_HINT),
    ],
  ])('%s when it is missing', async (_, autoPull, find) => {
    renderSection(buildRuntime({ state: 'model_missing', model: MODEL, autoPull }));

    expect(await screen.findByText(LABELS.ENABLE_BLOCKED_HINT_MODEL)).toBeInTheDocument();
    expect(find()).toBeInTheDocument();
  });

  it('shows a passed check and the license warning of a model outside the catalog', async () => {
    const typed = 'custom-model:1b';
    const warning = 'This license does not allow commercial use.';
    const validate = mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME_VALIDATE, {
      data: { ok: true, model: typed, license: 'research', warning, capabilities: [] },
    });
    const { user } = renderSection(
      buildRuntime({ state: 'model_missing', model: typed }),
      configSeed(typed),
    );

    await clickButton(user, LABELS.VALIDATE_BUTTON);

    expect(await screen.findByText(warning)).toBeInTheDocument();
    expect(validate.calls[0].body).toEqual({ model: typed });
    await waitFor(() => expect(screen.getAllByText(MESSAGES.MODEL_VALID)).toHaveLength(2));
  });

  it('groups the offered models by tier, with their facts and fit, and no deprecated one', async () => {
    const { user } = renderSection(buildRuntime());

    await user.click(await screen.findByRole('combobox', { name: LABELS.MODEL_LABEL }));

    for (const tier of Object.values(LABELS.MODEL_TIERS)) {
      expect(await screen.findByText(tier)).toBeInTheDocument();
    }
    expect(screen.getByText('IBM · Apache-2.0 · 708 MB · 1.1 GiB memory')).toBeInTheDocument();
    expect(screen.getByText('Alibaba · Apache-2.0 · 1.4 GB · 2.4 GiB memory')).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_RECOMMENDED)).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_FIT_LABELS.fits)).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_FIT_LABELS.tight)).toBeInTheDocument();
    // The picked model's fit shows under the picker too.
    expect(screen.getAllByText(LABELS.MODEL_FIT_LABELS.needs_memory)).toHaveLength(2);
    expect(screen.queryByText(LABELS.MODEL_DEPRECATED)).not.toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_TIER_OTHER)).not.toBeInTheDocument();
  });

  it('keeps a saved deprecated model, marks it and says why it cannot be installed', async () => {
    const deprecated = 'qwen2.5:7b';
    const { user } = renderSection(
      buildRuntime({ state: 'model_missing', model: deprecated }),
      configSeed(deprecated),
    );

    expect(await screen.findByText(LABELS.MODEL_FIT_NOTES.needs_gpu)).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_NEEDS('8.0 GiB', true))).toBeInTheDocument();
    expect(shown(screen.getByRole('group', { name: LABELS.PROFILE_CLI_TEXT }))).toHaveTextContent(
      LABELS.PROFILE_CLI_COMMAND('gpu'),
    );
    const install = screen.getByRole('button', { name: new RegExp(LABELS.INSTALL_MODEL_BUTTON) });
    expect(install).toBeDisabled();
    await user.hover(install);
    expect(await screen.findByRole('tooltip')).toHaveTextContent(LABELS.MODEL_FIT_NOTES.needs_gpu);

    await user.click(screen.getByRole('combobox', { name: LABELS.MODEL_LABEL }));
    expect(await screen.findByText(LABELS.MODEL_DEPRECATED)).toBeInTheDocument();
  });

  it('lists a model outside the catalog under its own group, without facts', async () => {
    const { user } = renderSection(buildRuntime(), configSeed('custom-model:1b'));

    expect(await screen.findByText(LABELS.ACTIVE_MODEL_LABEL)).toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_DOWNLOAD_LABEL)).not.toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_LICENSE_LABEL)).not.toBeInTheDocument();

    await user.click(screen.getByRole('combobox', { name: LABELS.MODEL_LABEL }));
    expect(await screen.findByText(LABELS.MODEL_TIER_OTHER)).toBeInTheDocument();
  });

  it('shows the facts of an installed model the catalog does not list', async () => {
    const custom = buildModel({
      tag: 'llama3.2:3b',
      publisher: '',
      tier: '',
      status: 'custom',
      license: { name: '', url: '', category: 0 },
      installed: true,
      sizeBytes: 0,
      memoryMiB: 0,
      fit: 'unknown',
      digestMatches: false,
      warning: 'Custom terms.',
    });
    const { user } = renderSection(
      buildRuntime({ model: custom.tag }),
      configSeed(custom.tag),
      buildModels({ managed: false, models: [custom] }),
    );

    expect(await screen.findByText(LABELS.MODEL_LICENSE_UNKNOWN)).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_UNMANAGED_HINT)).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_DIGEST_WARNING)).toBeInTheDocument();
    expect(screen.getByText(custom.warning)).toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_DOWNLOAD_LABEL)).not.toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_NEEDS_LABEL)).not.toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_SOURCE_LABEL)).not.toBeInTheDocument();

    // Its row in the picker has the same license line and no fit.
    await user.click(screen.getByRole('combobox', { name: LABELS.MODEL_LABEL }));
    await waitFor(() => expect(screen.getAllByText(LABELS.MODEL_LICENSE_UNKNOWN)).toHaveLength(2));
    expect(screen.queryByText(LABELS.MODEL_FIT_LABELS.fits)).not.toBeInTheDocument();
  });

  it('shows the picked model facts, its license link and the commands that resize the runtime', async () => {
    const { user } = renderSection(buildRuntime({ model: 'qwen3:1.7b' }), configSeed('qwen3:1.7b'));

    expect(await screen.findByText('1.4 GB')).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_NEEDS('2.4 GiB', false))).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Apache-2.0' })).toHaveAttribute(
      'href',
      'https://www.apache.org/licenses/LICENSE-2.0',
    );
    expect(screen.getByRole('link', { name: 'ollama.com/library/qwen3:1.7b' })).toBeInTheDocument();
    expect(screen.getByText(LABELS.MODEL_FIT_NOTES.tight)).toBeInTheDocument();
    const block = screen.getByRole('group', { name: LABELS.PROFILE_CLI_TEXT });
    expect(shown(block)).toHaveTextContent('telark insights enable --profile cpu4');

    await user.click(within(block).getByRole('tab', { name: LABELS.COMMAND_TABS.HELM }));

    expect(shown(block)).toHaveTextContent(
      flat(
        LABELS.PROFILE_HELM_COMMAND([
          'ollama.resources.requests.memory=4Gi',
          'ollama.resources.limits.cpu=4',
        ]),
      ),
    );
  });

  it('keeps the picker usable when the catalog cannot be read', async () => {
    mockInsightsApi();
    mockServerError('analyzer', Endpoints.INSIGHTS.RUNTIME_MODELS);
    const { user } = renderApp(<AIInsightsSection />, { seed: configSeed(MODEL) });

    expect(await screen.findByText(LABELS.ACTIVE_MODEL_LABEL)).toBeInTheDocument();
    await user.click(screen.getByRole('combobox', { name: LABELS.MODEL_LABEL }));
    expect(await screen.findByRole('option', { name: MODEL })).toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_LICENSE_LABEL)).not.toBeInTheDocument();
  });

  it.each(Object.entries(LABELS.RUNTIME_REASONS))(
    'puts the runtime reason %s in words',
    async (reason, text) => {
      renderSection(buildRuntime({ state: 'model_missing', model: MODEL, reason }));

      expect(await screen.findByText(text)).toBeInTheDocument();
    },
  );

  it('moves the install progress forward only', async () => {
    const runtime = buildRuntime({
      state: 'pulling',
      model: MODEL,
      reason: 'downloading',
      pull: { ...pullEvent(50, 100), status: 'pulling' },
    });
    const { stream, runtimeReads } = renderSection(runtime);
    expect(await screen.findByText('50%')).toBeInTheDocument();
    // The stream's connect reads the runtime once more: let it land before the events.
    await waitFor(() => expect(runtimeReads.calls.length).toBeGreaterThanOrEqual(2));

    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_PULL, pullEvent(0, 0));
    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_PULL, pullEvent(80, 100));
    expect(await screen.findByText('80%')).toBeInTheDocument();

    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_PULL, pullEvent(10, 100));
    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_CHANGED, {
      ...runtime,
      reason: 'verifying',
    });
    expect(await screen.findByText('verifying')).toBeInTheDocument();
    expect(screen.getByText('80%')).toBeInTheDocument();
  });
});

describe('AI insights model install', () => {
  const SAVED_MODEL = C.MODELS.DEFAULT;
  const pulling = buildRuntime({ state: 'pulling', model: MODEL });
  const pullFailed = buildRuntime({ state: 'model_missing', model: MODEL, reason: 'pull failed' });
  const installed = buildRuntime({ state: 'ready', model: MODEL });
  const SAVED_BODY = { ai: { enabled: false, model: MODEL, autoAnalyze: false } };

  const statusText = (runtime: AnalyzerRuntime) =>
    runtime.reason || LABELS.RUNTIME_STATE_LABELS[runtime.state];

  // The saved model is missing, so Install offers the picked one; the refresh after it reads `afterInstall`.
  const installModel = async (savedModel: string, afterInstall: AnalyzerRuntime) => {
    const view = renderSection(
      buildRuntime({ state: 'model_missing', model: savedModel }),
      configSeed(savedModel),
    );
    mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME_PULL, { data: pulling as never });
    mockEndpoint('exporter', Endpoints.GLOBALCONFIG.GET, { data: SAVED_BODY });
    // The stream's connect reads the runtime once more: let it land before the pull starts.
    await waitFor(() => expect(view.runtimeReads.calls.length).toBeGreaterThanOrEqual(2));
    const picker = screen.getByRole('combobox', { name: LABELS.MODEL_LABEL });
    await pickSelectOption(view.user, picker, new RegExp(`^${MODEL}Alibaba`));
    mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME, { data: afterInstall as never });

    await clickButton(view.user, LABELS.INSTALL_MODEL_BUTTON);
    // The picked model needs far more memory than the runtime requests: the install is confirmed.
    const dialog = await findDialog();
    expect(dialog).toHaveTextContent(LABELS.INSTALL_CONFIRM_BODY(MODEL, '3.6 GiB'));
    expect(dialog).toHaveTextContent(
      LABELS.INSTALL_CONFIRM_NOTE(LABELS.PROFILE_CLI_COMMAND('cpu4')),
    );
    await view.user.click(
      within(dialog).getByRole('button', { name: new RegExp(LABELS.INSTALL_MODEL_BUTTON) }),
    );

    expect(await screen.findByText(statusText(afterInstall))).toBeInTheDocument();
    return view;
  };

  const endPull = async (stream: Parameters<typeof pushInsightEvent>[0], end: AnalyzerRuntime) => {
    mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME, { data: end as never });
    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_CHANGED, end);
  };

  it('keeps Save, the picker and Check model off while the model installs', async () => {
    const { user } = await installModel(SAVED_MODEL, pulling);

    expect(screen.getByRole('combobox', { name: LABELS.MODEL_LABEL })).toBeDisabled();
    expect(screen.getByRole('button', { name: LABELS.VALIDATE_BUTTON })).toBeDisabled();
    const save = screen.getByRole('button', { name: LABELS.SAVE_BUTTON });
    expect(save).toBeDisabled();
    await user.hover(save);
    expect(await screen.findByRole('tooltip')).toHaveTextContent(LABELS.SAVE_PULLING_TOOLTIP);
  });

  it('says why a model outside the list is not installed', async () => {
    const moved = 'qwen3:4b';
    const { user } = renderSection(
      buildRuntime({ state: 'model_missing', model: moved }),
      configSeed(moved),
    );
    mockEndpoint(
      'analyzer',
      Endpoints.INSIGHTS.RUNTIME_PULL,
      { data: { code: 'model_not_allowed' } },
      { status: 400 },
    );

    await clickButton(user, LABELS.INSTALL_MODEL_BUTTON);

    expect(await screen.findByText(INSIGHT_ERROR_MESSAGES.model_not_allowed)).toBeInTheDocument();
  });

  it('installs nothing when the memory confirmation is canceled', async () => {
    const { user } = renderSection(buildRuntime({ state: 'model_missing', model: MODEL }));
    const pull = mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME_PULL, {
      data: pulling as never,
    });

    await clickButton(user, LABELS.INSTALL_MODEL_BUTTON);
    const dialog = await findDialog();
    await user.click(within(dialog).getByRole('button', { name: BUTTON_TEXTS.CANCEL }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(pull.calls).toHaveLength(0);
  });

  it('says why the server refused a model the volume cannot hold', async () => {
    const saved = C.MODELS.DEFAULT;
    const { user } = renderSection(
      buildRuntime({ state: 'model_missing', model: saved }),
      configSeed(saved),
    );
    mockEndpoint(
      'analyzer',
      Endpoints.INSIGHTS.RUNTIME_PULL,
      { data: { code: 'insufficient_disk' } },
      { status: 409 },
    );

    await clickButton(user, LABELS.INSTALL_MODEL_BUTTON);

    expect(await screen.findByText(INSIGHT_ERROR_MESSAGES.insufficient_disk)).toBeInTheDocument();
  });

  it('names the saved model active, not the one it downloads', async () => {
    await installModel(SAVED_MODEL, pulling);
    // antd's hidden accessibility list repeats the options' values.
    const outsidePicker = { ignore: '[role="option"]' };

    // Each model has its row in the picker's list. The saved one is also the active model, and the
    // downloading one is only the picker's selection.
    expect(screen.getAllByText(SAVED_MODEL, outsidePicker)).toHaveLength(2);
    expect(screen.getAllByText(MODEL, outsidePicker)).toHaveLength(2);
  });

  it.each<[string, Record<string, unknown>, number, string]>([
    ['confirms it', { data: {} }, 200, MESSAGES.SAVE_SUCCESS],
    [
      'shows why the server refused it',
      { message: 'ai.model is invalid' },
      422,
      'ai.model is invalid',
    ],
  ])('saves the installed model once its download ends, and %s', async (_, body, status, text) => {
    const { stream } = await installModel(SAVED_MODEL, pulling);
    const patch = mockEndpoint('exporter', Endpoints.GLOBALCONFIG.PATCH, body, { status });

    await endPull(stream, installed);

    expect(await screen.findByText(text)).toBeInTheDocument();
    expect(patch.calls).toHaveLength(1);
    expect(patch.calls[0].body).toEqual(SAVED_BODY);
  });

  it.each<[string, string, AnalyzerRuntime, AnalyzerRuntime]>([
    ['the download fails', SAVED_MODEL, pulling, pullFailed],
    ['the model is the saved one', MODEL, pulling, installed],
    ['the download fails before it shows', SAVED_MODEL, pullFailed, installed],
  ])('saves nothing when %s', async (_, savedModel, afterInstall, end) => {
    const { stream } = await installModel(savedModel, afterInstall);
    const patch = mockEndpoint('exporter', Endpoints.GLOBALCONFIG.PATCH, { data: {} });

    await endPull(stream, end);

    expect(await screen.findByText(statusText(end))).toBeInTheDocument();
    // A save would have reached the server before a later event shows.
    await pushInsightEvent(stream, INSIGHT_EVENTS.RUNTIME_CHANGED, { ...end, reason: 'settled' });
    expect(await screen.findByText('settled')).toBeInTheDocument();
    expect(patch.calls).toHaveLength(0);
  });
});
