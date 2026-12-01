import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Endpoints } from '../../../../constants';
import {
  clickButton,
  mockEndpoint,
  mockServerError,
  renderApp,
  type StoreSeed,
} from '../../../../test';
import { buildRuntime } from '../../../../test/factories/insights';
import { seedGlobalConfig } from '../../../../test/helpers/featureApi';
import { mockInsightsApi, pushInsightEvent } from '../../../../test/helpers/insightsApi';
import { INSIGHT_EVENTS, type AnalyzerRuntime } from '../../../insights';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import AIInsightsSection from './AIInsightsSection';

const MODEL = 'qwen3:4b';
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

  it('explains how to install a missing runtime and copies the command', async () => {
    const { user } = renderSection(buildRuntime({ state: 'absent', reason: 'no ollama' }));

    expect(await screen.findByText(LABELS.RUNTIME_STATE_LABELS.absent)).toBeInTheDocument();
    expect(screen.getByText('no ollama')).toBeInTheDocument();
    expect(screen.getByDisplayValue(LABELS.HELM_HINT_COMMAND)).toBeInTheDocument();

    await clickButton(user, LABELS.COPY_BUTTON);

    expect(await screen.findByText(MESSAGES.COPIED)).toBeInTheDocument();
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
