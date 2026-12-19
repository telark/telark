import { screen, waitFor, within } from '@testing-library/react';
import { Link, Route, Routes } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { APP_ROUTES, Endpoints, EMPTY_VALUE } from '../../../constants';
import { DATA_VIEW_ERROR_CONSTANTS } from '../../../components/shared/dataViewError.constants';
import {
  clickButton,
  currentLocation,
  mockEndpoint,
  mockHeldEndpoint,
  mockServerError,
  openSelectOptions,
  renderApp,
  setLayoutWidth,
} from '../../../test';
import { mockApplicationImages } from '../../../test/helpers/imagesApi';
import {
  buildApplicationContainer,
  buildApplicationImages,
  buildDigestEvent,
  buildImageInventory,
  buildImageRepository,
  buildImageVersion,
  buildRegistryMeta,
  buildRepositorySummary,
  buildScanSummary,
  buildScanTotals,
  buildVersionUsage,
  buildWorkloadPull,
  buildWorkloadRef,
  digestOf,
} from '../../../test/factories/images';
import { buildImageComparison } from '../../../test/factories/compare';
import { COMPARE_TEXTS as CT } from '../constants/compare';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_TEXTS } from '../constants/images';
import { SCAN_TEXTS } from '../constants/scan';
import type { ImageRepository } from '../models/images';
import { versionOptions } from '../utils/compare';
import { imageDetailsRoute, imageDetailsState, shortDigest } from '../utils/images';
import ImageDetailPage from './ImageDetailPage';

const NAME = 'registry.example.com/team/checkout';
const REFUSAL = 'name is not a normalized repository';
const ROUTE = `${APP_ROUTES.IMAGE_DETAILS}?name=${encodeURIComponent(NAME)}`;
const MIB = 1024 * 1024;
const U = T.USAGE;

const renderDetail = (repository: ImageRepository | null, status = 200) => {
  const read = mockEndpoint(
    'discovery',
    Endpoints.IMAGES.REPOSITORY,
    repository ? { data: repository as never } : { message: REFUSAL },
    { status },
  );
  return { ...renderApp(<ImageDetailPage />, { route: ROUTE }), read };
};

const tab = (name: string) => screen.findByRole('tab', { name: new RegExp(`^${name}`) });

const openTab = async (user: ReturnType<typeof renderApp>['user'], name: string) => {
  await user.click(await tab(name));
  return screen.findByRole('tabpanel', { name: new RegExp(`^${name}`) });
};

const tableIn = async (panel: HTMLElement) => within(panel).findByRole('table');
const bodyRows = (table: HTMLElement) => within(table).getAllByRole('row').slice(1);
const headersOf = (table: HTMLElement) =>
  within(table)
    .getAllByRole('columnheader')
    .map((th) => th.textContent)
    .filter(Boolean);

const versionsPanel = () =>
  screen.findByRole('tabpanel', { name: new RegExp(`^${T.TABS.VERSIONS}`) });
const versionRows = async () => bodyRows(await tableIn(await versionsPanel()));
const nowSec = () => Math.floor(Date.now() / 1000);
const daysAgo = (days: number) => nowSec() - days * 86_400;
const V = T.VERSION_COLUMNS;
// Text split over spans: the element of that tag that holds all of it.
const spanning =
  (text: string, tag = 'SPAN') =>
  (_: string, element: Element | null) =>
    element?.tagName === tag && element.textContent === text;

describe('ImageDetailPage versions', () => {
  it('lists the versions in the order discovery sent, with no order note', async () => {
    const versions = [buildImageVersion({ tags: ['1.27'] }), buildImageVersion({ tags: ['1.25'] })];
    const { read } = renderDetail(buildImageRepository({ versions }));

    const rows = await versionRows();
    expect(rows.map((row) => within(row).getByText(/^1\.2/).textContent)).toEqual(['1.27', '1.25']);
    expect(await tab(T.TABS.VERSIONS)).toHaveTextContent('2');
    expect(screen.queryByText(T.ORDER_UNKNOWN)).not.toBeInTheDocument();
    expect(screen.getByText(T.USAGE_LEGEND)).toBeInTheDocument();
    expect(read.calls[0].url.searchParams.get('name')).toBe(NAME);
  });

  it('shows what each version scanned, or why it did not, while scanning is on', async () => {
    setLayoutWidth(1920);
    const versions = [
      buildImageVersion({
        tags: ['1.3'],
        scan: buildScanSummary({
          findings: buildScanTotals({ critical: 2, high: 1 }, { high: 1 }),
        }),
      }),
      buildImageVersion({
        tags: ['1.2'],
        scan: buildScanSummary({ state: 'failed', reason: 'timeout', findings: undefined }),
      }),
      buildImageVersion({ tags: ['1.1'], scan: buildScanSummary({ findings: buildScanTotals() }) }),
      buildImageVersion({ tags: ['1.0'] }),
    ];
    renderDetail(buildImageRepository({ versions, scanning: { available: true, enabled: true } }));

    const table = await tableIn(await versionsPanel());
    expect(headersOf(table)).toContain(V.VULNERABILITIES);
    const [found, failed, clean, pending] = bodyRows(table);
    const { COUNT, SEVERITY } = SCAN_TEXTS;
    expect(within(found).getByText(COUNT(2, SEVERITY.CRITICAL))).toBeInTheDocument();
    expect(within(found).getByText(COUNT(1, SEVERITY.HIGH))).toBeInTheDocument();
    expect(within(found).getByText(SCAN_TEXTS.TOTAL(3, 1))).toBeInTheDocument();
    expect(within(failed).getByText(SCAN_TEXTS.FAILED)).toBeInTheDocument();
    expect(
      within(failed).getByText(new RegExp(SCAN_TEXTS.REASONS.timeout, 'i')),
    ).toBeInTheDocument();
    expect(within(clean).getByText(SCAN_TEXTS.NONE)).toBeInTheDocument();
    expect(within(pending).getByText(SCAN_TEXTS.PENDING)).toBeInTheDocument();
  });

  it('says the order is unknown when the tags share no version scheme, and drops Trails', async () => {
    renderDetail(buildImageRepository({ orderKnown: false }));

    expect(await screen.findByText(T.ORDER_UNKNOWN)).toBeInTheDocument();
    expect(headersOf(await tableIn(await versionsPanel()))).not.toContain(V.TRAILS);
  });

  // The widths the Versions table gets at 1440px with the sidebar open, at 1280px, and at 1024px.
  it.each([
    [1084, [V.TAG, V.BUILT, V.TRAILS, V.RUNNING_IN, V.CPU, V.MEMORY, V.RESTARTS]],
    [924, [V.TAG, V.BUILT, V.TRAILS, V.RUNNING_IN, V.MEMORY]],
    [668, [V.TAG, V.BUILT, V.RUNNING_IN]],
  ])(
    'fits the versions in %ipx, dropping the least important columns first',
    async (width, headers) => {
      setLayoutWidth(width);
      renderDetail(buildImageRepository({ versions: [buildImageVersion(), buildImageVersion()] }));

      expect(headersOf(await tableIn(await versionsPanel()))).toEqual(headers);
    },
  );

  it('marks local, moved, untagged and stopped versions, and one not read yet', async () => {
    const stopped = buildImageVersion({
      local: true,
      tagMoved: true,
      tags: [],
      running: false,
      workloads: [],
      workloadsTotal: 0,
    });
    renderDetail(buildImageRepository({ versions: [stopped] }));

    const [row] = await versionRows();
    expect(within(row).getByText(T.LOCAL)).toBeInTheDocument();
    expect(within(row).getByText(IMAGES_TEXTS.TAG_MOVED)).toBeInTheDocument();
    expect(within(row).getByText(T.NO_TAG)).toBeInTheDocument();
    expect(within(row).getByText(T.NOT_READ)).toBeInTheDocument();
    expect(within(row).getByText(T.FIRST_SEEN_PREFIX, { exact: false })).toBeInTheDocument();
    expect(within(row).getByText(T.LAST_SEEN_PREFIX, { exact: false })).toBeInTheDocument();
    expect(within(row).queryByText(/payments\//)).not.toBeInTheDocument();
    expect(within(row).getAllByText(U.NONE)).toHaveLength(2);
    expect(within(row).getByText(shortDigest(stopped.digest))).toHaveAttribute(
      'title',
      stopped.digest,
    );
  });

  it('shows how far each version trails, when it was built, and what failed to read', async () => {
    const versions = [
      buildImageVersion({ behind: 0, registry: buildRegistryMeta({ created: daysAgo(8) }) }),
      buildImageVersion({ behind: 1, registry: buildRegistryMeta({ state: 'authentication' }) }),
      buildImageVersion({ behind: 3, registry: buildRegistryMeta({ created: undefined }) }),
      buildImageVersion({
        registry: buildRegistryMeta({ created: nowSec(), sizeBytes: undefined }),
      }),
      buildImageVersion({
        registry: buildRegistryMeta({ created: undefined, sizeBytes: undefined }),
      }),
    ];
    renderDetail(buildImageRepository({ versions }));

    const [newest, oneBehind, threeBehind, fresh, undated] = await versionRows();
    expect(within(newest).getByText(T.NEWEST)).toBeInTheDocument();
    expect(within(newest).getByText(T.BUILT_AGE(T.AGE(8), '61.4 MB'))).toBeInTheDocument();
    expect(
      within(newest).getByText(`linux/amd64, ${T.REVISION(buildRegistryMeta().revision!)}`),
    ).toBeInTheDocument();
    expect(within(oneBehind).getByText(T.BEHIND(1))).toBeInTheDocument();
    expect(
      within(oneBehind).getByText(T.READ_FAILED(T.READ_FAILURES.authentication)),
    ).toBeInTheDocument();
    expect(within(oneBehind).queryByText(/MB/)).not.toBeInTheDocument();
    expect(within(threeBehind).getByText(T.BEHIND(3))).toBeInTheDocument();
    expect(
      within(threeBehind).getByText(T.FIRST_SEEN_PREFIX, { exact: false }),
    ).toBeInTheDocument();
    expect(within(threeBehind).getByText('61.4 MB')).toBeInTheDocument();
    expect(within(fresh).getByText(T.BUILT_AGE(T.AGE(0)))).toBeInTheDocument();
    expect(within(undated).queryByText(/MB/)).not.toBeInTheDocument();
  });

  it('leaves out the registry facts a version lacks', async () => {
    const bare = buildRegistryMeta({ sizeBytes: undefined, revision: undefined, os: undefined });
    renderDetail(buildImageRepository({ versions: [buildImageVersion({ registry: bare })] }));

    const [row] = await versionRows();
    expect(within(row).getByText('amd64')).toBeInTheDocument();
  });

  it("shows the day's median against the request, the live use before it, and its marks on hover", async () => {
    const usage = buildVersionUsage();
    const spread = {
      cpu: { median: 140, p95: 180 },
      memory: { median: 200 * MIB, p95: 240 * MIB },
    };
    const noRequest = buildVersionUsage({
      requests: { cpuMillis: 0, memoryBytes: 0 },
      limits: { cpuMillis: 0, memoryBytes: 0 },
    });
    const versions = [
      buildImageVersion({ usage, health: { score: 90, reasons: [], at: 0, ...spread } }),
      buildImageVersion({ usage }),
      buildImageVersion({ usage: noRequest }),
      buildImageVersion({ usage: undefined, health: { score: 90, reasons: [], at: 0, ...spread } }),
      buildImageVersion({
        usage: buildVersionUsage({ used: { cpuMillis: 450, memoryBytes: 300 * MIB } }),
      }),
      buildImageVersion({
        usage: buildVersionUsage({
          used: { cpuMillis: 0, memoryBytes: 0 },
          requests: { cpuMillis: 0, memoryBytes: 0 },
          limits: { cpuMillis: 0, memoryBytes: 0 },
        }),
      }),
    ];
    renderDetail(buildImageRepository({ versions }));

    const [day, live, unset, stopped, hot, idle] = await versionRows();
    expect(within(day).getByText(spanning('140 / 250m request'))).toBeInTheDocument();
    expect(within(day).getByText(spanning('200 / 256 request'))).toBeInTheDocument();
    expect(
      within(day).getByTitle(U.DETAIL(true, '140m', '180m', '250m', '500m')),
    ).toBeInTheDocument();
    expect(within(live).getByText(spanning('118 / 250m request'))).toBeInTheDocument();
    expect(
      within(live).getByTitle(U.DETAIL(false, '231 MiB', undefined, '256 MiB')),
    ).toBeInTheDocument();
    expect(within(unset).getByText(U.NO_REQUEST('118'))).toBeInTheDocument();
    expect(within(stopped).getByText(U.NO_REQUEST('140'))).toBeInTheDocument();
    expect(within(hot).getByText(spanning('450 / 250m request'))).toBeInTheDocument();
    expect(within(idle).getAllByText(U.NO_REQUEST('0'))).toHaveLength(2);
  });

  it('says where each version runs, and counts its restarts and OOM kills', async () => {
    const storefront = { name: 'storefront', displayName: 'Storefront' };
    const versions = [
      buildImageVersion({
        applications: [storefront],
        applicationsTotal: 1,
        pods: 6,
        workloadsTotal: 2,
        restarts: 5,
        oomKills: 1,
      }),
      buildImageVersion({ restarts: 0 }),
    ];
    renderDetail(buildImageRepository({ versions }));

    const [owned, plain] = await versionRows();
    expect(within(owned).getByRole('link', { name: 'Storefront' })).toHaveAttribute(
      'href',
      '/applications/storefront',
    );
    expect(within(owned).getByText(T.RUNNING_STATS(6, 2))).toBeInTheDocument();
    expect(within(owned).getByText(spanning('5 ' + T.OOM_KILLS(1)))).toBeInTheDocument();
    expect(within(plain).getByText(/^payments\/deployment\//)).toBeInTheDocument();
    expect(within(plain).getByText('0')).toBeInTheDocument();
  });

  it('names the first workload and puts the rest, and what the record left out, in its tooltip', async () => {
    const workloads = [buildWorkloadRef({ name: 'api' }), buildWorkloadRef({ name: 'worker' })];
    renderDetail(
      buildImageRepository({ versions: [buildImageVersion({ workloads, workloadsTotal: 25 })] }),
    );

    const [row] = await versionRows();
    expect(within(row).getByText('payments/deployment/api (app)')).toBeInTheDocument();
    expect(
      within(row).getByRole('button', {
        name: `payments/deployment/worker (app), ${T.WORKLOADS_MORE(23)}`,
      }),
    ).toHaveTextContent('+24');
  });

  it('says when no version is recorded, with nothing to compare', async () => {
    renderDetail(buildImageRepository({ versions: [] }));

    expect(await screen.findByText(T.VERSIONS_EMPTY)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Compare 2 versions/ })).not.toBeInTheDocument();
    expect(screen.queryByText(T.USAGE_LEGEND)).not.toBeInTheDocument();
  });

  it('copies the full digest', async () => {
    const version = buildImageVersion();
    const { user } = renderDetail(buildImageRepository({ versions: [version] }));

    await clickButton(user, T.COPY_LABEL(version.digest));

    expect(await screen.findByText(T.COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(version.digest);
  });

  it("says so when the digest can't be copied", async () => {
    const version = buildImageVersion();
    const { user } = renderDetail(buildImageRepository({ versions: [version] }));
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));

    await clickButton(user, T.COPY_LABEL(version.digest));

    expect(await screen.findByText(T.COPY_FAILED)).toBeInTheDocument();
  });
});

describe('ImageDetailPage compare picks', () => {
  const NEWEST = buildImageVersion({ digest: digestOf(1), tags: ['2.14.0'] });
  const PREVIOUS = buildImageVersion({ digest: digestOf(2), tags: ['2.13.4'] });
  const OLDEST = buildImageVersion({ digest: digestOf(3), tags: ['2.11.0'] });
  const pick = (version: string) => T.PICK_LABEL(version);
  const compareButton = () => screen.getByRole('button', { name: /Compare 2 versions/ });
  const answer = () =>
    mockEndpoint('discovery', Endpoints.IMAGES.COMPARE, {
      data: buildImageComparison() as never,
    });

  it('starts on the two newest and opens Compare on the pair picked, older before newer', async () => {
    const read = answer();
    const { user } = renderDetail(buildImageRepository({ versions: [NEWEST, PREVIOUS, OLDEST] }));
    await versionRows();
    expect(screen.getByRole('checkbox', { name: pick('2.14.0') })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: pick('2.13.4') })).toBeChecked();

    // A third pick replaces the earliest one.
    await user.click(screen.getByRole('checkbox', { name: pick('2.11.0') }));
    expect(screen.getByRole('checkbox', { name: pick('2.14.0') })).not.toBeChecked();
    await user.click(compareButton());

    expect(await tab(T.TABS.COMPARE)).toHaveAttribute('aria-selected', 'true');
    await waitFor(() => expect(read.calls.length).toBeGreaterThan(0));
    const params = read.calls.at(-1)!.url.searchParams;
    expect([params.get('a'), params.get('b')]).toEqual([OLDEST.digest, PREVIOUS.digest]);
    // The dropdowns keep the versions' own order, the picked pair included.
    const before = await screen.findByRole('combobox', { name: CT.BEFORE });
    expect(await openSelectOptions(user, before)).toEqual(
      versionOptions([NEWEST, PREVIOUS, OLDEST]).map((option) => option.label),
    );
  });

  it('orders an unordered pair by when each was first seen', async () => {
    const read = answer();
    const older = buildImageVersion({ digest: digestOf(4), tags: ['main'], firstSeen: 100 });
    const newer = buildImageVersion({ digest: digestOf(5), tags: ['edge'], firstSeen: 200 });
    const { user } = renderDetail(
      buildImageRepository({ orderKnown: false, versions: [older, newer] }),
    );
    await versionRows();

    await user.click(compareButton());

    await waitFor(() => expect(read.calls.length).toBeGreaterThan(0));
    const params = read.calls.at(-1)!.url.searchParams;
    expect([params.get('a'), params.get('b')]).toEqual([older.digest, newer.digest]);
  });

  it('shows neither picks nor the Compare button for a single version', async () => {
    renderDetail(buildImageRepository({ versions: [NEWEST] }));
    await versionRows();

    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Compare 2 versions/ })).not.toBeInTheDocument();
  });

  it('turns Compare off until two versions are picked', async () => {
    const { user } = renderDetail(buildImageRepository({ versions: [NEWEST, PREVIOUS] }));
    await versionRows();

    await user.click(screen.getByRole('checkbox', { name: pick('2.13.4') }));

    expect(compareButton()).toBeDisabled();
  });
});

describe('ImageDetailPage facts', () => {
  const versions = [
    buildImageVersion({ registry: buildRegistryMeta({ created: 100, arch: 'arm64' }) }),
    buildImageVersion({ registry: buildRegistryMeta() }),
    buildImageVersion(),
  ];

  it('describes the newest build, where it lives and who pulls it', async () => {
    const pulls = [
      buildWorkloadPull({ secrets: ['regcred', 'mirror'] }),
      buildWorkloadPull({ secrets: ['regcred'] }),
    ];
    renderDetail(
      buildImageRepository({ versions, pulls, health: { score: 64, reasons: [], at: 0 } }),
    );

    expect(await screen.findByRole('heading', { name: 'team/checkout' })).toBeInTheDocument();
    expect(screen.getByLabelText(IMAGES_TEXTS.HEALTH_LABEL(64))).toHaveTextContent('64');
    expect(screen.getByText('mirror, regcred')).toBeInTheDocument();
    expect(screen.queryByText(IMAGES_TEXTS.PUBLIC)).not.toBeInTheDocument();
    expect(screen.getByText(T.FACTS.NEWEST_BUILD)).toBeInTheDocument();
    expect(screen.getByText('61.4 MB')).toBeInTheDocument();
    expect(screen.getByText('linux/amd64, linux/arm64')).toBeInTheDocument();
    expect(screen.getByText('3f9c2ab1d4e5')).toHaveAttribute('title', buildRegistryMeta().revision);
    const source = screen.getByRole('link', { name: 'git.example.com/team/checkout' });
    expect(source).toHaveAttribute('href', 'https://git.example.com/team/checkout');
    expect(source).toHaveAttribute('rel', 'noopener noreferrer');
    const registry = screen.getByRole('link', { name: new RegExp(T.OPEN_REGISTRY) });
    expect(registry).toHaveAttribute('href', 'https://registry.example.com/team/checkout');
    expect(registry).toHaveAttribute('target', '_blank');
    expect(registry).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('names the applications, the authors and how long the oldest running version has run', async () => {
    const apps = [
      { name: 'storefront', displayName: 'Storefront' },
      { name: 'checkout', displayName: '' },
      { name: 'billing', displayName: 'Billing' },
    ];
    renderDetail(
      buildImageRepository({
        versions: [
          buildImageVersion({ registry: buildRegistryMeta({ authors: 'test@example.com' }) }),
        ],
        applications: apps,
        applicationsTotal: 3,
        oldestSince: daysAgo(74),
        lineup: [true, false, false, true],
      }),
    );

    expect(await screen.findByRole('link', { name: 'Storefront' })).toHaveAttribute(
      'href',
      '/applications/storefront',
    );
    expect(screen.getByRole('link', { name: 'checkout' })).toBeInTheDocument();
    expect(screen.getByText('+1')).toBeInTheDocument();
    expect(screen.getByText('test@example.com')).toBeInTheDocument();
    expect(screen.getByText(T.FACTS.OLDEST_RUNNING)).toBeInTheDocument();
    expect(screen.getByText(spanning(`${T.AGE(74)}, ${T.BEHIND(3)}`, 'DD'))).toBeInTheDocument();
  });

  it('gives only the age when the order is unknown', async () => {
    renderDetail(buildImageRepository({ orderKnown: false, oldestSince: daysAgo(2) }));

    expect(await screen.findByText(T.FACTS.OLDEST_RUNNING)).toBeInTheDocument();
    expect(screen.getByText(T.AGE(2))).toBeInTheDocument();
  });

  it('shows no facts and no pull secret line before the registry read anything', async () => {
    renderDetail(buildImageRepository());

    expect(await screen.findByRole('heading', { name: 'team/checkout' })).toBeInTheDocument();
    expect(screen.queryByText(T.FACTS.NEWEST_BUILD)).not.toBeInTheDocument();
    expect(screen.queryByText(T.FACTS.OLDEST_RUNNING)).not.toBeInTheDocument();
    expect(screen.queryByText(/Pull secrets/)).not.toBeInTheDocument();
  });

  it('copies the reference, and says so when it cannot', async () => {
    const { user } = renderDetail(buildImageRepository());

    await clickButton(user, T.COPY_REFERENCE);

    expect(await screen.findByText(T.REFERENCE_COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(NAME);
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));

    await clickButton(user, T.COPY_REFERENCE);

    expect(await screen.findByText(T.REFERENCE_COPY_FAILED)).toBeInTheDocument();
  });
});

describe('ImageDetailPage tabs', () => {
  const STOREFRONT = { name: 'storefront', displayName: 'Storefront' };
  const BILLING = { name: 'billing', displayName: '' };
  const GONE = { name: 'gone', displayName: 'Gone' };

  const mockInventory = () =>
    mockEndpoint('discovery', Endpoints.IMAGES.LIST, {
      data: buildImageInventory([
        buildRepositorySummary({ repository: 'other' }),
        buildRepositorySummary({ repository: NAME, applications: [STOREFRONT, BILLING, GONE] }),
      ]) as never,
    });

  it('groups the workloads that pull the image by application, with their pull secrets', async () => {
    mockInventory();
    const names = mockApplicationImages({
      storefront: buildApplicationImages([
        buildApplicationContainer({ name: 'web' }),
        buildApplicationContainer({ name: 'sidecar', repository: 'other' }),
      ]),
      billing: buildApplicationImages([buildApplicationContainer({ name: 'invoices' })]),
      // Named by the inventory, gone from discovery since.
      gone: 404,
    });
    const pulls = [
      buildWorkloadPull({ name: 'web', secrets: ['regcred', 'mirror'] }),
      buildWorkloadPull({ name: 'cron', secrets: [] }),
    ];
    const { user } = renderDetail(buildImageRepository({ pulls }));

    const panel = await openTab(user, T.TABS.APPLICATIONS);
    const rows = bodyRows(await tableIn(panel));

    expect(
      rows.map((row) =>
        within(row)
          .getAllByRole('cell')
          .map((c) => c.textContent),
      ),
    ).toEqual([
      ['Storefront', 'payments/deployment/web', 'regcred, mirror'],
      ['billing', 'payments/deployment/invoices', T.APPS.NO_SECRET],
      [T.APPS.NOT_IN_APP, 'payments/deployment/cron', T.APPS.NO_SECRET],
    ]);
    expect(within(rows[0]).getByRole('link', { name: 'Storefront' })).toHaveAttribute(
      'href',
      '/applications/storefront',
    );
    expect(names.sort((a, b) => a.localeCompare(b))).toEqual(['billing', 'gone', 'storefront']);
  });

  it('says when no workload pulls the image', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.LIST, { data: buildImageInventory([]) as never });
    const { user } = renderDetail(buildImageRepository());

    const panel = await openTab(user, T.TABS.APPLICATIONS);

    expect(await within(panel).findByText(T.APPS.EMPTY)).toBeInTheDocument();
  });

  it('shows the failure and reads again on retry', async () => {
    mockInventory();
    mockApplicationImages({ storefront: 500, billing: 500, gone: 500 });
    const { user } = renderDetail(buildImageRepository());
    const panel = await openTab(user, T.TABS.APPLICATIONS);
    expect(await within(panel).findByText(T.APPS.LOAD_FAILED)).toBeInTheDocument();
    mockApplicationImages({
      storefront: buildApplicationImages([]),
      billing: buildApplicationImages([]),
      gone: buildApplicationImages([]),
    });

    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await within(panel).findByText(T.APPS.EMPTY)).toBeInTheDocument();
  });

  it('holds the compare mount point', async () => {
    const { user } = renderDetail(buildImageRepository());

    const panel = await openTab(user, T.TABS.COMPARE);

    expect(within(panel).getByText(T.COMPARE_PLACEHOLDER.TITLE)).toBeInTheDocument();
  });

  // The widths the History table gets at 1440px with the sidebar open, at 1280px, and at 1024px.
  const H = T.HISTORY_COLUMNS;
  it.each([
    [1084, [H.WHEN, H.WORKLOAD, H.CONTAINER, H.TAG, H.FROM, H.TO, H.TAG_MOVED]],
    [924, [H.WHEN, H.WORKLOAD, H.TAG, H.FROM, H.TO, H.TAG_MOVED]],
    [668, [H.WHEN, H.WORKLOAD, H.TO, H.TAG_MOVED]],
  ])(
    'fits the history in %ipx, dropping the least important columns first',
    async (width, headers) => {
      setLayoutWidth(width);
      const { user } = renderDetail(buildImageRepository({ history: [buildDigestEvent()] }));

      const table = await tableIn(await openTab(user, T.TABS.HISTORY));

      expect(
        within(table)
          .getAllByRole('columnheader')
          .map((th) => th.textContent),
      ).toEqual(headers);
    },
  );

  it('lists the digest changes, a moved tag and an untagged image', async () => {
    const history = [
      buildDigestEvent({ tagMoved: true, from: digestOf(1), to: digestOf(2) }),
      buildDigestEvent({ tag: '', name: 'worker' }),
    ];
    const { user } = renderDetail(buildImageRepository({ history }));

    const [moved, untagged] = bodyRows(await tableIn(await openTab(user, T.TABS.HISTORY)));
    expect(within(moved).getByText(IMAGES_TEXTS.TAG_MOVED)).toBeInTheDocument();
    expect(within(moved).getByText(shortDigest(digestOf(2)))).toBeInTheDocument();
    expect(within(untagged).getByText('payments/deployment/worker')).toBeInTheDocument();
    expect(within(untagged).getByText(EMPTY_VALUE)).toBeInTheDocument();
  });

  it('says when no digest change is recorded', async () => {
    const { user } = renderDetail(buildImageRepository({ history: [] }));

    const panel = await openTab(user, T.TABS.HISTORY);

    expect(within(panel).getByText(T.HISTORY_EMPTY.TITLE)).toBeInTheDocument();
    expect(within(panel).getByText(T.HISTORY_EMPTY.DESCRIPTION)).toBeInTheDocument();
    expect(within(panel).queryByRole('table')).not.toBeInTheDocument();
  });
});

describe('ImageDetailPage by image name', () => {
  const OTHER = 'ghcr.io/other/checkout';
  const SHORT_ROUTE = `${APP_ROUTES.IMAGE_DETAILS}?name=checkout`;
  const mockNamed = (...repositories: string[]) => {
    mockEndpoint('discovery', Endpoints.IMAGES.LIST, {
      data: buildImageInventory(
        repositories.map((repository) => buildRepositorySummary({ repository })),
      ) as never,
    });
    return mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: buildImageRepository() as never,
    });
  };

  it('opens the one repository that has the name', async () => {
    const read = mockNamed(NAME, 'ghcr.io/team/checkout-api');
    renderApp(<ImageDetailPage />, { route: SHORT_ROUTE });

    expect(await tab(T.TABS.VERSIONS)).toBeInTheDocument();
    expect(read.calls[0].url.searchParams.get('name')).toBe(NAME);
  });

  it.each([
    ['no repository', [OTHER.replace('checkout', 'web')], T.NOT_FOUND.TITLE],
    ['several repositories', [NAME, OTHER], T.AMBIGUOUS.TITLE],
  ])('opens nothing when %s has the name', async (_case, repositories, title) => {
    const read = mockNamed(...repositories);
    renderApp(<ImageDetailPage />, { route: SHORT_ROUTE });

    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument();
    expect(read.calls).toHaveLength(0);
  });

  it('opens the repository its link means when several have the name', async () => {
    const read = mockNamed(NAME, OTHER);
    const { user } = renderApp(
      <>
        <Link to={imageDetailsRoute(OTHER)} state={imageDetailsState(OTHER)}>
          open
        </Link>
        <Routes>
          <Route path={APP_ROUTES.IMAGE_DETAILS} element={<ImageDetailPage />} />
          <Route path="*" element={null} />
        </Routes>
      </>,
    );

    await user.click(screen.getByRole('link', { name: 'open' }));

    expect(await tab(T.TABS.VERSIONS)).toBeInTheDocument();
    expect(currentLocation()).toBe(SHORT_ROUTE);
    expect(read.calls[0].url.searchParams.get('name')).toBe(OTHER);
  });
});

describe('ImageDetailPage states', () => {
  it('shows a not-found page for an unknown repository', async () => {
    renderDetail(null, 404);

    expect(await screen.findByRole('heading', { name: T.NOT_FOUND.TITLE })).toBeInTheDocument();
  });

  it("shows the server's reason for a refused name", async () => {
    renderDetail(null, 400);

    expect(await screen.findByText(T.LOAD_FAILED)).toBeInTheDocument();
    expect(screen.getByText(REFUSAL)).toBeInTheDocument();
  });

  it('reads again on retry after a failure', async () => {
    mockServerError('discovery', Endpoints.IMAGES.REPOSITORY);
    const { user } = renderApp(<ImageDetailPage />, { route: ROUTE });
    await screen.findByText(DATA_VIEW_ERROR_CONSTANTS.LABELS.GENERIC_MESSAGE);
    mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: buildImageRepository() as never,
    });

    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await tab(T.TABS.VERSIONS)).toBeInTheDocument();
  });

  it('names only the image in its breadcrumb, the full reference under the heading', async () => {
    renderDetail(buildImageRepository({ pulls: [] }));
    await tab(T.TABS.VERSIONS);

    expect(screen.getByText('checkout')).toBeInTheDocument();
    expect(screen.getAllByText(NAME)).toHaveLength(1);
    expect(screen.getByText(IMAGES_TEXTS.PUBLIC)).toBeInTheDocument();
  });

  it('goes back to the list from its breadcrumb', async () => {
    const { user } = renderDetail(buildImageRepository());
    await tab(T.TABS.VERSIONS);

    await user.click(screen.getByText(IMAGES_TEXTS.TITLE));

    await waitFor(() => expect(currentLocation()).toBe(APP_ROUTES.IMAGES));
  });

  it('drops an answer that lands after the page closed', async () => {
    const held = mockHeldEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: buildImageRepository() as never,
    });
    const { unmount } = renderApp(<ImageDetailPage />, { route: ROUTE });
    await waitFor(() => expect(held.calls).toHaveLength(1));

    unmount();
    held.release();

    await waitFor(() => expect(screen.queryByRole('heading')).not.toBeInTheDocument());
  });
});
