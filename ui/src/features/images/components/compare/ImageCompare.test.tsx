import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Endpoints } from '../../../../constants';
import { DATA_VIEW_ERROR_CONSTANTS } from '../../../../components/shared/dataViewError.constants';
import {
  clickButton,
  mockEndpoint,
  mockServerError,
  openSelectOptions,
  pickSelectOption,
  renderApp,
} from '../../../../test';
import {
  buildCompareSide,
  buildImageComparison,
  buildVerdict,
} from '../../../../test/factories/compare';
import { buildImageVersion, digestOf } from '../../../../test/factories/images';
import { COMPARE_TEXTS as CT } from '../../constants/compare';
import { IMAGE_DETAIL_TEXTS as T } from '../../constants/images';
import type { ImageComparison } from '../../models/compare';
import { versionOptions } from '../../utils/compare';
import { shortDigest } from '../../utils/images';
import ImageCompare from './ImageCompare';

const REPOSITORY = 'registry.example.com/team/checkout';
const MIB = 1_048_576;
const NEWEST = buildImageVersion({ digest: digestOf(1), tags: ['2.14.0'] });
const PREVIOUS = buildImageVersion({ digest: digestOf(2), tags: ['2.13.4'] });
const OLDEST = buildImageVersion({ digest: digestOf(3), tags: [] });
const WEB = { namespace: 'payments', kind: 'deployment', name: 'checkout', container: 'app' };
const CANARY = { ...WEB, name: 'checkout-canary' };

const answer = (comparison: ImageComparison) =>
  mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, { data: comparison as never });

const renderCompare = (versions = [NEWEST, PREVIOUS, OLDEST], orderKnown = true) =>
  renderApp(<ImageCompare repository={REPOSITORY} versions={versions} orderKnown={orderKnown} />);

const sent = (call: { url: URL }) => Object.fromEntries(call.url.searchParams);

describe('ImageCompare', () => {
  it('says there is nothing to compare with one version', () => {
    renderCompare([NEWEST]);

    expect(screen.getByText(T.COMPARE_PLACEHOLDER.TITLE)).toBeInTheDocument();
    expect(screen.getByText(CT.ONE_VERSION)).toBeInTheDocument();
  });

  it('compares the newest version with the one before it, side by side', async () => {
    const regression = buildImageComparison({
      verdicts: [buildVerdict({ outcome: 'higher', changePercent: 27, confidence: 'medium' })],
      sides: {
        a: buildCompareSide({ health: { score: 92, reasons: [], at: 1 } }),
        b: buildCompareSide({
          health: { score: 64, reasons: ['memory_near_limit'], at: 1 },
          memory: { ...buildCompareSide().memory, median: 231 * MIB },
        }),
      },
    });
    const read = answer(regression);
    renderCompare();

    expect(await screen.findByText(CT.PILLS.UP('Memory', 27))).toBeInTheDocument();
    expect(sent(read.calls[0])).toEqual({ name: REPOSITORY, a: PREVIOUS.digest, b: NEWEST.digest });
    expect(screen.getByText('2.13.4')).toBeInTheDocument();
    expect(screen.getByText('2.14.0')).toBeInTheDocument();
    expect(screen.getByText(`${CT.HEALTH} 64`)).toBeInTheDocument();
    expect(screen.getByText(CT.HEALTH_REASONS.memory_near_limit)).toBeInTheDocument();
    expect(screen.getByRole('table', { name: CT.GROUPS.NETWORK })).toBeInTheDocument();
    expect(screen.getByText(CT.CHARTS.MEMORY)).toBeInTheDocument();
    const compute = screen.getByRole('table', { name: CT.GROUPS.COMPUTE });
    expect(within(compute).getByText('+27%')).toBeInTheDocument();
  });

  it('opens on the pair it is given, with every version listed in its own order', async () => {
    const versions = [NEWEST, PREVIOUS, OLDEST];
    const read = answer(buildImageComparison());
    const { user } = renderApp(
      <ImageCompare
        repository={REPOSITORY}
        versions={versions}
        orderKnown
        startPair={{ a: 2, b: 1 }}
      />,
    );

    await waitFor(() => expect(read.calls.length).toBeGreaterThan(0));
    expect(sent(read.calls[0])).toEqual({ name: REPOSITORY, a: OLDEST.digest, b: PREVIOUS.digest });
    const before = await screen.findByRole('combobox', { name: CT.BEFORE });
    expect(await openSelectOptions(user, before)).toEqual(
      versionOptions(versions).map((option) => option.label),
    );
  });

  it('reads again for another pair and lets a shared workload be chosen', async () => {
    const read = answer(buildImageComparison({ candidates: [WEB, CANARY], workload: WEB }));
    const { user } = renderCompare([NEWEST, PREVIOUS, OLDEST], false);
    const before = await screen.findByRole('combobox', { name: CT.BEFORE });

    await pickSelectOption(
      user,
      before,
      `${shortDigest(OLDEST.digest)} · ${shortDigest(OLDEST.digest)}`,
    );
    await waitFor(() => expect(read.calls).toHaveLength(2));
    expect(sent(read.calls[1]).a).toBe(OLDEST.digest);

    const workload = await screen.findByRole('combobox', { name: CT.WORKLOAD });
    await pickSelectOption(user, workload, 'payments/deployment/checkout-canary/app');
    await waitFor(() => expect(read.calls).toHaveLength(3));
    expect(sent(read.calls[2]).workload).toBe('payments/deployment/checkout-canary/app');
  });

  it.each([
    ['sampling is off', buildImageComparison({ enabled: false }), CT.OFF.TITLE],
    [
      'sampling is off with an empty read',
      buildImageComparison({ enabled: false, tier: 0 }),
      CT.OFF.TITLE,
    ],
    ['no usage on one side', buildImageComparison({ tier: 0 }), CT.NO_DATA.TITLE],
  ])('shows when %s', async (_case, comparison, title) => {
    answer(comparison);
    renderCompare();

    expect(await screen.findByText(title)).toBeInTheDocument();
  });

  it('shows no data for a workload that does not run both versions', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, { message: 'not found' }, { status: 404 });
    renderCompare();

    expect(await screen.findByText(CT.NO_DATA.TITLE)).toBeInTheDocument();
  });

  it('says what the last sample missed', async () => {
    answer(
      buildImageComparison({ metricsAvailable: false, kubeletAvailable: false, capped: true }),
    );
    renderCompare();

    for (const note of [CT.NOTES.METRICS, CT.NOTES.KUBELET, CT.NOTES.CAPPED]) {
      expect(await screen.findByText(note)).toBeInTheDocument();
    }
  });

  it('retries a failed read', async () => {
    mockServerError('discovery', Endpoints.IMAGES.COMPARE);
    const { user } = renderCompare();

    expect(await screen.findByText(CT.LOAD_FAILED)).toBeInTheDocument();
    answer(buildImageComparison({ tier: 3, workload: null, rollout: null }));
    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await screen.findByText(CT.PILLS.CROSS)).toBeInTheDocument();
    const network = screen.getByRole('table', { name: CT.GROUPS.NETWORK });
    expect(within(network).getAllByRole('row')).toHaveLength(6);
  });
});
