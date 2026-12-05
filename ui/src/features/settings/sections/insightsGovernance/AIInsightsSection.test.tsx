import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Endpoints } from '../../../../constants';
import {
  clickButton,
  mockEndpoint,
  mockServerError,
  pickSelectOption,
  renderApp,
  type StoreSeed,
} from '../../../../test';
import { buildRuntime } from '../../../../test/factories/insights';
import { seedGlobalConfig } from '../../../../test/helpers/featureApi';
import { mockInsightsApi, pushInsightEvent } from '../../../../test/helpers/insightsApi';
import { INSIGHT_EVENTS, type AnalyzerRuntime } from '../../../insights';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import AIInsightsSection from './AIInsightsSection';

const MODEL = 'qwen3:4b-instruct';
const { LABELS, MESSAGES } = C;

const configSeed = (model: string): StoreSeed =>
  seedGlobalConfig({ ai: { enabled: false, model, autoAnalyze: false } });

const renderSection = (runtime: AnalyzerRuntime, seed: StoreSeed = configSeed(MODEL)) => {
  const api = mockInsightsApi({ runtime });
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

  it('explains how to install a missing runtime, with the telark CLI first', async () => {
    renderSection(buildRuntime({ state: 'absent', reason: 'no ollama' }));

    expect(await screen.findByText(LABELS.RUNTIME_STATE_LABELS.absent)).toBeInTheDocument();
    expect(screen.getByText('no ollama')).toBeInTheDocument();
    const [cli, helm] = screen.getAllByRole('textbox');
    expect(cli).toHaveValue(LABELS.CLI_HINT_COMMAND);
    expect(helm).toHaveValue(LABELS.HELM_HINT_COMMAND);
  });

  it.each([
    [LABELS.CLI_HINT_TEXT, LABELS.CLI_HINT_COMMAND],
    [LABELS.HELM_HINT_TEXT, LABELS.HELM_HINT_COMMAND],
  ])('copies the command under "%s"', async (text, command) => {
    const { user } = renderSection(buildRuntime({ state: 'absent' }));

    expect(await screen.findByRole('textbox', { name: text })).toHaveValue(command);

    await clickButton(user, `${LABELS.COPY_BUTTON} ${command}`);

    expect(await screen.findByText(MESSAGES.COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(command);
  });

  it('says when the browser refuses the copy', async () => {
    const { user } = renderSection(buildRuntime({ state: 'absent' }));
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValueOnce(new Error('denied'));

    await clickButton(user, `${LABELS.COPY_BUTTON} ${LABELS.CLI_HINT_COMMAND}`);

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

  it('shows a passed check and its research-only license', async () => {
    const validate = mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME_VALIDATE, {
      data: { ok: true, model: MODEL, license: 'research', warning: 'research', capabilities: [] },
    });
    const { user } = renderSection(buildRuntime({ state: 'model_missing', model: MODEL }));

    await clickButton(user, LABELS.VALIDATE_BUTTON);

    expect(await screen.findByText(LABELS.LICENSE_WARNING)).toBeInTheDocument();
    expect(validate.calls[0].body).toEqual({ model: MODEL });
    await waitFor(() => expect(screen.getAllByText(MESSAGES.MODEL_VALID)).toHaveLength(2));
  });

  it('lists no model facts for a model outside the catalog', async () => {
    renderSection(buildRuntime(), configSeed('custom-model:1b'));

    expect(await screen.findByText(LABELS.ACTIVE_MODEL_LABEL)).toBeInTheDocument();
    expect(screen.queryByText(LABELS.MODEL_DOWNLOAD_LABEL)).not.toBeInTheDocument();
  });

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
    await pickSelectOption(view.user, picker, new RegExp(`^${MODEL} `));
    mockEndpoint('analyzer', Endpoints.INSIGHTS.RUNTIME, { data: afterInstall as never });

    await clickButton(view.user, LABELS.INSTALL_MODEL_BUTTON);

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

  it('names the saved model active, not the one it downloads', async () => {
    await installModel(SAVED_MODEL, pulling);
    // antd's hidden accessibility list repeats the options' values.
    const outsidePicker = { ignore: '[role="option"]' };

    expect(screen.getByText(SAVED_MODEL, outsidePicker)).toBeInTheDocument();
    expect(screen.queryByText(MODEL, outsidePicker)).not.toBeInTheDocument();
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
