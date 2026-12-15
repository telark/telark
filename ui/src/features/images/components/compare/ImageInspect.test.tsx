import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { Endpoints } from '../../../../constants';
import { mockEndpoint, mockServerError, pickSelectOption, renderApp } from '../../../../test';
import { buildCompareSide, buildImageComparison } from '../../../../test/factories/compare';
import { buildImageVersion, digestOf } from '../../../../test/factories/images';
import { pickSectionsView } from '../../../../test/helpers/sectionsView';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import type { ImageComparison } from '../../models/compare';
import { shortDigest } from '../../utils/images';
import ImageInspect from './ImageInspect';

const REPOSITORY = 'registry.example.com/team/checkout';
const NEWEST = buildImageVersion({ digest: digestOf(1), tags: ['2.14.0'], running: false });
const RUNNING = buildImageVersion({ digest: digestOf(2), tags: ['2.13.4'], running: true });
const WEB = { namespace: 'payments', kind: 'deployment', name: 'checkout', container: 'app' };
const CANARY = { ...WEB, name: 'checkout-canary' };

const answer = (comparison: ImageComparison) =>
  mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, { data: comparison as never });

const renderVersion = () =>
  renderApp(
    <ImageInspect repository={REPOSITORY} versions={[NEWEST, RUNNING]} orderKnown={true} />,
  );

const sent = (call: { url: URL }) => Object.fromEntries(call.url.searchParams);

describe('ImageInspect', () => {
  afterEach(() => localStorage.clear());

  it('reads the newest running version alone and shows every row without a change', async () => {
    const read = answer(
      buildImageComparison({
        verdicts: [],
        sides: {
          a: buildCompareSide({
            workloads: 2,
            hours: 30,
            health: { score: 64, reasons: [], at: 1 },
          }),
          b: buildCompareSide({ workloads: 0, hours: 0 }),
        },
      }),
    );
    renderVersion();

    const compute = await screen.findByRole('table', { name: CT.GROUPS.COMPUTE });
    expect(sent(read.calls[0])).toEqual({ name: REPOSITORY, a: RUNNING.digest });
    expect(screen.getByText('2.13.4')).toBeInTheDocument();
    expect(screen.getByText(CT.SPAN(CT.WORKLOADS(2), CT.HOUR_COUNT(30)))).toBeInTheDocument();
    expect(screen.getByText(`${CT.HEALTH} 64`)).toBeInTheDocument();
    expect(within(compute).getByRole('row', { name: /CPU median 112m/ })).toBeInTheDocument();
    expect(screen.getByRole('table', { name: CT.GROUPS.SIZING })).toBeInTheDocument();
    expect(screen.getByText(CT.CHARTS.MEMORY)).toBeInTheDocument();
  });

  it('reads again for another version and lets its workload be chosen', async () => {
    const read = answer(buildImageComparison({ candidates: [WEB, CANARY], workload: WEB }));
    const { user } = renderVersion();
    const version = await screen.findByRole('combobox', { name: CT.SINGLE.VERSION });

    await pickSelectOption(user, version, `2.14.0 · ${shortDigest(NEWEST.digest)}`);
    await waitFor(() => expect(read.calls).toHaveLength(2));
    expect(sent(read.calls[1]).a).toBe(NEWEST.digest);

    const workload = await screen.findByRole('combobox', { name: CT.WORKLOAD });
    await pickSelectOption(user, workload, 'payments/deployment/checkout-canary/app');
    await waitFor(() => expect(read.calls).toHaveLength(3));
    expect(sent(read.calls[2])).toEqual({
      name: REPOSITORY,
      a: NEWEST.digest,
      workload: 'payments/deployment/checkout-canary/app',
    });
  });

  it.each([
    [
      'sampling is off',
      buildImageComparison({
        enabled: false,
        tier: 0,
        sides: { a: buildCompareSide({ hours: 0 }), b: buildCompareSide({ hours: 0 }) },
      }),
      CT.SINGLE.OFF_DESCRIPTION,
    ],
    [
      'the version has no hours yet',
      buildImageComparison({
        tier: 0,
        sides: { a: buildCompareSide({ hours: 0 }), b: buildCompareSide({ hours: 0 }) },
      }),
      CT.SINGLE.NO_DATA.TITLE,
    ],
  ])('shows when %s', async (_case, comparison, text) => {
    answer(comparison);
    renderVersion();

    expect(await screen.findByText(text)).toBeInTheDocument();
  });

  it('shows no data for a workload that does not run the version', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, { message: 'not found' }, { status: 404 });
    renderVersion();

    expect(await screen.findByText(CT.SINGLE.NO_DATA.TITLE)).toBeInTheDocument();
  });

  it('says when the read failed', async () => {
    mockServerError('discovery', Endpoints.IMAGES.COMPARE);
    renderVersion();

    expect(await screen.findByText(CT.SINGLE.LOAD_FAILED)).toBeInTheDocument();
  });

  it('shows one group per tab, kept apart from the Compare choice', async () => {
    const read = answer(buildImageComparison());
    const { user } = renderVersion();
    expect(await screen.findByRole('table', { name: CT.GROUPS.NETWORK })).toBeInTheDocument();

    await pickSectionsView(user, 'tabs');

    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(
      Object.values(CT.GROUPS),
    );
    expect(screen.getByText(CT.CHARTS.MEMORY)).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: CT.GROUPS.STORAGE }));
    expect(screen.getByRole('table', { name: CT.GROUPS.STORAGE })).toBeInTheDocument();
    expect(screen.queryByRole('table', { name: CT.GROUPS.COMPUTE })).not.toBeInTheDocument();
    expect(read.calls).toHaveLength(1);
    expect(localStorage.getItem(CC.INSPECT_VIEW_STORAGE_KEY)).toBe('tabs');
    expect(localStorage.getItem(CC.COMPARE_VIEW_STORAGE_KEY)).toBeNull();
  });
});
