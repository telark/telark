import { act, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import {
  BUTTON_TEXTS,
  CARD_MORE_TEXT,
  EMPTY_VALUE,
  Endpoints,
  FILTER_PANEL,
  HTTP_HEADERS,
  LIST_TOOLBAR,
  MENU_LABELS,
} from '../../../constants';
import { NO_PERMISSION_CONSTANTS } from '../../../components/shared/noPermission.constants';
import { DATA_VIEW_ERROR_CONSTANTS } from '../../../components/shared/dataViewError.constants';
import { CONNECTIVITY_CONSTANTS } from '../../../constants/pages/connectivity';
import AppRoutes from '../../../routes/AppRoutes';
import {
  clickButton,
  currentLocation,
  mockEndpoint,
  mockHeldEndpoint,
  mockNetworkError,
  mockServerError,
  pickSelectOption,
  renderApp,
  searchList,
  seedWithoutScope,
  setLayoutWidth,
} from '../../../test';
import { applyFilters, filterChipLabels } from '../../../test/helpers/filterPanel';
import { signIn } from '../../../test/helpers/session';
import { findPanel } from '../../../test/helpers/panel';
import {
  buildImageInventory,
  buildImageRepository,
  buildRepositorySummary,
  buildScanTotals,
} from '../../../test/factories/images';
import { SCAN_TEXTS } from '../constants/scan';
import { IMAGE_DETAIL_TEXTS, IMAGES_CONFIG, IMAGES_TEXTS as T } from '../constants/images';
import type { ImageAppRef, ImageInventory } from '../models/images';
import ImagesPage from './ImagesPage';

const API = 'payments-api';
const WORKER = 'billing-worker';
const repo = (name: string) => `registry.example.com/team/${name}`;
const MIB = 1024 * 1024;
const ROWS = [
  buildRepositorySummary({
    repository: repo(WORKER),
    pods: 5,
    namespaces: ['billing'],
    running: 2,
    newestTag: '4.2.0',
    lineup: [true, false, false, true],
  }),
  buildRepositorySummary({
    repository: repo(API),
    pods: 1,
    namespaces: ['payments'],
    tagMoved: true,
    tags: ['1.0', '1.1', '1.2', '1.3'],
    running: 3,
    newestTag: '1.3',
    lineup: [true, true, true],
    usage: {
      containers: 1,
      used: { cpuMillis: 10, memoryBytes: 230 * MIB },
      requests: { cpuMillis: 0, memoryBytes: 256 * MIB },
      limits: { cpuMillis: 0, memoryBytes: 280 * MIB },
    },
    pullSecrets: ['regcred'],
    registryUrl: 'https://registry.example.com/team/payments-api',
  }),
];

// These tests read the Ledger table; ImageCards.test.tsx covers the cards and the toggle.
const LEDGER = { settings: { imagesView: 'ledger' as const } };

const mockInventory = (inventory: ImageInventory, etag = '') =>
  mockEndpoint(
    'discovery',
    Endpoints.IMAGES.LIST,
    { data: inventory as never },
    {
      headers: etag ? { [HTTP_HEADERS.STANDARD.ETAG]: etag } : {},
    },
  );

const renderPage = async (inventory = buildImageInventory(ROWS)) => {
  const list = mockInventory(inventory, 'tag-1');
  const view = renderApp(<ImagesPage />);
  return { ...view, list };
};

// Each row's repository, which its path cell carries whole in its title.
const rowNames = (): string[] =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map((row) => within(within(row).getAllByRole('cell')[0]).getAllByTitle(/./)[0].title);

describe('ImagesPage', () => {
  beforeEach(() => {
    signIn(LEDGER);
  });

  it.each([
    ['inventory is off', buildImageInventory([], { enabled: false }), T.OFF],
    ['first collection runs', buildImageInventory([], { collectedAt: 0 }), T.COLLECTING],
    ['no image runs', buildImageInventory([]), T.EMPTY],
  ])('shows its own page while the %s', async (_case, inventory, copy) => {
    await renderPage(inventory);

    expect(await screen.findByRole('heading', { name: copy.TITLE })).toBeInTheDocument();
    expect(screen.getByText(copy.DESCRIPTION)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('lists every repository, sorted by name, with its facts', async () => {
    await renderPage();

    expect(await screen.findByTitle(repo(API))).toHaveTextContent('team/payments-api');
    expect(rowNames()).toEqual([repo(WORKER), repo(API)]);
    for (const column of Object.values(T.COLUMNS).filter(
      (c) => c !== T.COLUMNS.HEALTH && c !== T.COLUMNS.VULNERABILITIES,
    )) {
      expect(screen.getByRole('columnheader', { name: column })).toBeInTheDocument();
    }
    const api = screen.getByRole('row', { name: new RegExp(API) });
    expect(within(api).getByRole('link', { name: 'registry.example.com' })).toHaveAttribute(
      'href',
      'https://registry.example.com/team/payments-api',
    );
    expect(within(api).getByText('1.3')).toBeInTheDocument();
    expect(within(api).getByText(IMAGE_DETAIL_TEXTS.BEHIND(2))).toBeInTheDocument();
    expect(within(api).getByText('90%')).toBeInTheDocument();
    expect(
      within(api).getByTitle(T.MEMORY_TITLE('230 MiB', '256 MiB', '280 MiB')),
    ).toBeInTheDocument();
    expect(within(api).getByText('regcred')).toBeInTheDocument();
    const worker = screen.getByRole('row', { name: new RegExp(WORKER) });
    expect(within(worker).getByText(IMAGE_DETAIL_TEXTS.BEHIND(3))).toBeInTheDocument();
    expect(within(worker).getByText(T.PUBLIC)).toBeInTheDocument();
    expect(within(worker).getByText(IMAGE_DETAIL_TEXTS.USAGE.NONE)).toBeInTheDocument();
    expect(screen.queryByText(T.TRUNCATED)).not.toBeInTheDocument();
  });

  it('shows the worst version of each scanned repository and filters by severity', async () => {
    setLayoutWidth(1920);
    const scan = {
      scanned: 1,
      pending: 1,
      failed: 0,
      unsupported: 0,
      skipped: 0,
      worst: buildScanTotals({ critical: 2 }),
    };
    const { user } = await renderPage(
      buildImageInventory([{ ...ROWS[0], scan }, ROWS[1]], {
        scanning: { available: true, enabled: true },
      }),
    );
    await screen.findByTitle(repo(API));
    expect(screen.getByRole('columnheader', { name: T.COLUMNS.VULNERABILITIES })).toBeVisible();
    expect(screen.getByText(SCAN_TEXTS.PARTIAL(1, 2))).toBeInTheDocument();
    expect(screen.getByText(SCAN_TEXTS.PENDING)).toBeInTheDocument();

    await applyFilters(user, { [T.FILTER.BY_SEVERITY]: SCAN_TEXTS.SEVERITY.CRITICAL });

    await waitFor(() => expect(rowNames()).toEqual([repo(WORKER)]));
  });

  it('warns when the inventory was cut at its limit', async () => {
    await renderPage(buildImageInventory(ROWS, { truncated: true }));

    expect(await screen.findByText(T.TRUNCATED)).toBeInTheDocument();
  });

  it.each([
    [T.COLUMNS.PODS, [repo(API), repo(WORKER)]],
    [T.COLUMNS.OLDEST_TRAILS, [repo(API), repo(WORKER)]],
    [T.COLUMNS.VERSIONS, [repo(WORKER), repo(API)]],
  ])('sorts the loaded set by %s locally and marks the header', async (column, order) => {
    // Wide enough for every column, Pods included.
    setLayoutWidth(1920);
    const { user, list } = await renderPage();
    await screen.findByTitle(repo(API));

    const header = screen.getByRole('columnheader', { name: column });
    await user.click(within(header).getByRole('button'));

    expect(header).toHaveAttribute('aria-sort', 'ascending');
    expect(rowNames()).toEqual(order);
    expect(list.calls).toHaveLength(1);
    expect([...list.calls[0].url.searchParams.keys()]).toEqual([]);
  });

  it('sorts a repository the tags cannot order before any that trails', async () => {
    setLayoutWidth(1920);
    const unordered = buildRepositorySummary({ repository: repo('zeta'), running: 1 });
    const { user } = await renderPage(buildImageInventory([...ROWS, unordered]));
    await screen.findByTitle(repo(API));

    const header = screen.getByRole('columnheader', { name: T.COLUMNS.OLDEST_TRAILS });
    await user.click(within(header).getByRole('button'));

    expect(rowNames()).toEqual([repo('zeta'), repo(API), repo(WORKER)]);
  });

  it('shows what a repository without an order, applications, usage or running version lacks', async () => {
    await renderPage(
      buildImageInventory([
        buildRepositorySummary({
          repository: 'nginx',
          tags: [],
          lastChangedAt: 0,
          running: 0,
          usage: {
            containers: 1,
            used: { cpuMillis: 1, memoryBytes: 64 * MIB },
            requests: { cpuMillis: 0, memoryBytes: 0 },
            limits: { cpuMillis: 0, memoryBytes: 0 },
          },
        }),
      ]),
    );

    const [row] = (await screen.findAllByRole('row')).slice(1);
    // No order and no application.
    expect(within(row).getAllByText(EMPTY_VALUE)).toHaveLength(2);
    expect(within(row).getByText(T.NOT_RUNNING)).toBeInTheDocument();
    expect(
      within(row).getByText(IMAGE_DETAIL_TEXTS.USAGE.NO_REQUEST('64 MiB')),
    ).toBeInTheDocument();
    expect(within(row).queryByRole('link')).not.toBeInTheDocument();
  });

  it('pages the set and changes the page size', async () => {
    const rows = Array.from({ length: IMAGES_CONFIG.PAGE_SIZE + 5 }, () =>
      buildRepositorySummary(),
    );
    const { user } = await renderPage(buildImageInventory(rows));
    // The factory numbers names across the file, so any of them may sort onto the second page.
    await waitFor(() => expect(rowNames()).toHaveLength(IMAGES_CONFIG.PAGE_SIZE));

    await pickSelectOption(
      user,
      screen.getByRole('combobox'),
      String(IMAGES_CONFIG.PAGE_SIZE_OPTIONS[1]),
    );

    await waitFor(() => expect(rowNames()).toHaveLength(rows.length));
  });

  it.each([
    ['clears every filter from the toolbar', LIST_TOOLBAR.CLEAR_ALL_LABEL, false],
    ['resets the filters from the panel', BUTTON_TEXTS.RESET, true],
  ])('%s', async (_case, button, inPanel) => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));
    await applyFilters(user, { [T.FILTER.BY_NAMESPACE]: 'billing' });
    if (inPanel) await clickButton(user, FILTER_PANEL.TITLE);

    await clickButton(user, button);

    await waitFor(() => expect(rowNames()).toHaveLength(2));
  });

  it('closes the filter panel without applying anything', async () => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));
    await clickButton(user, FILTER_PANEL.TITLE);
    await findPanel();

    await clickButton(user, BUTTON_TEXTS.CLOSE);

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(rowNames()).toHaveLength(2);
  });

  it.each([
    [{ [T.FILTER.BY_NAMESPACE]: 'billing' }, [repo(WORKER)], 'billing'],
    [{ [T.FILTER.BY_TAG_MOVED]: T.FILTER.MOVED }, [repo(API)], T.FILTER.MOVED],
    [{ [T.FILTER.BY_TAG_MOVED]: T.FILTER.NOT_MOVED }, [repo(WORKER)], T.FILTER.NOT_MOVED],
  ])('filters by %j', async (filters, shown, chip) => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));

    await applyFilters(user, filters);

    await waitFor(() => expect(rowNames()).toEqual(shown));
    expect(filterChipLabels()).toEqual([chip]);
  });

  it('searches the repositories', async () => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));

    await searchList(user, T.SEARCH_PLACEHOLDER, API);

    await waitFor(() => expect(rowNames()).toEqual([repo(API)]));
  });

  it('shows every row again when its filter chip is removed', async () => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));
    await applyFilters(user, { [T.FILTER.BY_NAMESPACE]: 'billing' });

    await user.click(screen.getByRole('button', { name: LIST_TOOLBAR.REMOVE_CHIP_LABEL }));

    await waitFor(() => expect(rowNames()).toHaveLength(2));
  });

  it('keeps the page on a 304 and sends the last ETag', async () => {
    await renderPage();
    await screen.findByTitle(repo(API));
    const poll = mockEndpoint('discovery', Endpoints.IMAGES.LIST, {}, { status: 304 });

    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    await waitFor(() => expect(poll.calls).toHaveLength(1));
    expect(poll.calls[0].headers.get(HTTP_HEADERS.STANDARD.IF_NONE_MATCH)).toBe('tag-1');
    expect(screen.getByTitle(repo(API))).toBeInTheDocument();
  });

  it('keeps the shown inventory when a later poll fails', async () => {
    await renderPage();
    await screen.findByTitle(repo(API));
    const poll = mockServerError('discovery', Endpoints.IMAGES.LIST);

    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    await waitFor(() => expect(poll.calls).toHaveLength(1));
    expect(screen.getByTitle(repo(API))).toBeInTheDocument();
  });

  it('shows the failure, then the list after a retry', async () => {
    mockServerError('discovery', Endpoints.IMAGES.LIST);
    const { user } = renderApp(<ImagesPage />);

    expect(
      await screen.findByText(DATA_VIEW_ERROR_CONSTANTS.LABELS.DEFAULT_TITLE),
    ).toBeInTheDocument();
    mockInventory(buildImageInventory(ROWS));
    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await screen.findByTitle(repo(API))).toBeInTheDocument();
  });

  it('shows the unreachable state when the request never reaches the server', async () => {
    mockNetworkError('discovery', Endpoints.IMAGES.LIST);
    renderApp(<ImagesPage />);

    expect(await screen.findByText(CONNECTIVITY_CONSTANTS.UNREACHABLE.TITLE)).toBeInTheDocument();
  });

  it.each([
    [
      'a click',
      async (user: ReturnType<typeof renderApp>['user'], row: HTMLElement) => user.click(row),
    ],
    [
      'Enter',
      async (user: ReturnType<typeof renderApp>['user'], row: HTMLElement) => {
        row.focus();
        await user.keyboard('{Enter}');
      },
    ],
  ])('opens a repository with %s', async (_how, open) => {
    const { user } = await renderPage();
    const row = await screen.findByRole('row', { name: new RegExp(API) });

    await open(user, row);

    expect(currentLocation()).toBe('/inventory/repository?name=payments-api');
  });

  it('opens the registry link without opening the row', async () => {
    const { user } = await renderPage();
    await screen.findByTitle(repo(API));

    await user.click(screen.getByRole('link', { name: 'registry.example.com' }));

    expect(currentLocation()).toBe('/');
  });

  it('shows the no-access card and asks nothing without the images scope', async () => {
    signIn(LEDGER);
    const list = mockInventory(buildImageInventory(ROWS));
    renderApp(<AppRoutes />, { route: '/inventory', seed: seedWithoutScope('images') });

    expect(
      await screen.findByText(NO_PERMISSION_CONSTANTS.LABELS.TITLE(MENU_LABELS.IMAGES)),
    ).toBeInTheDocument();
    expect(list.calls).toHaveLength(0);
  });

  it('stops reading once the page closes', async () => {
    const held = mockHeldEndpoint('discovery', Endpoints.IMAGES.LIST, {}, { status: 500 });
    const { unmount } = renderApp(<ImagesPage />);
    await waitFor(() => expect(held.calls).toHaveLength(1));

    unmount();
    held.release();
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    expect(held.calls).toHaveLength(1);
  });

  it.each([
    ['list', '/inventory', 'team/payments-api'],
    ['detail', '/inventory/repository?name=payments-api', 'History'],
  ])('opens the %s page from its route with the images scope', async (_page, route, text) => {
    signIn(LEDGER);
    mockInventory(buildImageInventory(ROWS));
    mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: buildImageRepository({ repository: repo(API) }) as never,
    });
    renderApp(<AppRoutes />, { route });

    expect(await screen.findByText(text)).toBeInTheDocument();
  });
});

const STOREFRONT: ImageAppRef = { name: 'storefront', displayName: 'Storefront' };
const LEDGER_DB: ImageAppRef = { name: 'ledger-db', displayName: '' };
const CHECKOUT: ImageAppRef = { name: 'checkout', displayName: 'Checkout' };
const HEALTH = { score: 87, reasons: [], at: 0 };
const DAY_S = 86_400;
const nowS = () => Math.floor(Date.now() / 1000);
const WITH_APPS = [
  buildRepositorySummary({
    repository: repo(API),
    applications: [STOREFRONT, LEDGER_DB, CHECKOUT],
    applicationsTotal: 25,
    health: HEALTH,
    tagMoved: true,
    local: true,
    running: 2,
    newestTag: 'v2.14.0',
    lineup: [true, false, true],
    oldestSince: nowS() - 74 * DAY_S - 60,
    usage: {
      containers: 3,
      used: { cpuMillis: 10, memoryBytes: 230 * MIB },
      requests: { cpuMillis: 0, memoryBytes: 256 * MIB },
      limits: { cpuMillis: 0, memoryBytes: 0 },
    },
    pullSecrets: ['regcred'],
    registryUrl: 'https://registry.example.com/team/payments-api',
  }),
  buildRepositorySummary({ repository: 'nginx', applications: [], lastChangedAt: 0, running: 0 }),
  buildRepositorySummary({
    repository: repo(WORKER),
    applications: [CHECKOUT],
    newestTag: '1.0.0',
    lineup: [true],
    oldestSince: nowS() - 60,
  }),
];

describe('ImagesPage applications and health', () => {
  beforeEach(() => {
    signIn(LEDGER);
  });

  it('links each application, counts the rest the row holds, and shows the health column', async () => {
    setLayoutWidth(1920);
    const { user } = await renderPage(buildImageInventory(WITH_APPS));
    const row = await screen.findByRole('row', { name: new RegExp(API) });

    expect(screen.getByRole('columnheader', { name: T.COLUMNS.HEALTH })).toBeInTheDocument();
    expect(within(row).getByLabelText(T.HEALTH_LABEL(87))).toHaveTextContent('87');
    expect(within(row).getByRole('link', { name: 'Storefront' })).toHaveAttribute(
      'href',
      '/applications/storefront',
    );
    expect(within(row).getByRole('link', { name: 'ledger-db' })).toBeInTheDocument();
    expect(
      within(row).getByRole('button', { name: `Checkout, ${CARD_MORE_TEXT(22)}` }),
    ).toHaveTextContent('+23');

    // The "+N" opens its tooltip, never the row under it.
    await user.click(within(row).getByRole('button', { name: `Checkout, ${CARD_MORE_TEXT(22)}` }));
    expect(currentLocation()).toBe('/');

    await user.click(within(row).getByRole('link', { name: 'Storefront' }));

    expect(currentLocation()).toBe('/applications/storefront');
  });

  it('drops the least important columns first when the table runs out of room', async () => {
    setLayoutWidth(700);
    await renderPage();
    await screen.findByTitle(repo(API));

    await waitFor(() =>
      expect(
        screen.queryByRole('columnheader', { name: T.COLUMNS.MEMORY }),
      ).not.toBeInTheDocument(),
    );
    expect(screen.getByRole('columnheader', { name: T.COLUMNS.APPLICATIONS })).toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: T.COLUMNS.PODS })).not.toBeInTheDocument();
  });

  it('leaves the health column out until a row has a score', async () => {
    await renderPage();
    await screen.findByTitle(repo(API));

    expect(screen.queryByRole('columnheader', { name: T.COLUMNS.HEALTH })).not.toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: T.COLUMNS.APPLICATIONS })).toBeInTheDocument();
  });

  it('counts the shown applications when the row sends no total', async () => {
    await renderPage(
      buildImageInventory([
        buildRepositorySummary({
          repository: repo(API),
          applications: [STOREFRONT, LEDGER_DB, CHECKOUT],
        }),
      ]),
    );

    const row = await screen.findByRole('row', { name: new RegExp(API) });
    expect(within(row).getByRole('button', { name: 'Checkout' })).toHaveTextContent('+1');
  });

  it('filters by application', async () => {
    const { user } = await renderPage(buildImageInventory(WITH_APPS));
    await screen.findByTitle(repo(API));

    await applyFilters(user, { [T.FILTER.BY_APPLICATION]: 'Checkout' });

    await waitFor(() => expect(rowNames()).toEqual([repo(WORKER), repo(API)]));
    expect(filterChipLabels()).toEqual(['checkout']);
  });
});

const card = (name: string) => screen.findByRole('button', { name });
const userEndpoints = (id: string) => ({
  get: Endpoints.USERS.GET_BY_ID(id),
  patch: Endpoints.USERS.PATCH_BY_ID(id),
});
// The server holds more than the stored copy, so a save that keeps it read the record fresh.
const SERVER_SETTINGS = { timezone: 'Europe/Paris', theme: 'light' };

describe('ImagesPage cards', () => {
  const SCANNED = {
    scanned: 1,
    pending: 1,
    failed: 0,
    unsupported: 0,
    skipped: 0,
    worst: buildScanTotals({ critical: 2 }),
  };

  it.each([
    ['on', { available: true, enabled: true }, true],
    ['off', { available: true, enabled: false }, false],
  ])(
    'shows each card its scan result only while scanning is %s',
    async (_case, scanning, shown) => {
      signIn();
      await renderPage(buildImageInventory([{ ...ROWS[0], scan: SCANNED }, ROWS[1]], { scanning }));
      await card(repo(API));

      const { COUNT, SEVERITY, PARTIAL, PENDING } = SCAN_TEXTS;
      for (const text of [COUNT(2, SEVERITY.CRITICAL), PARTIAL(1, 2), PENDING]) {
        expect(screen.queryByText(text) !== null).toBe(shown);
      }
    },
  );

  it('opens on the cards, each with its registry, versions, applications, memory and pull secret', async () => {
    signIn();
    const { user } = await renderPage(buildImageInventory(WITH_APPS));
    await card(repo(API));

    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(screen.getByText('team/payments-api')).toHaveAttribute('title', repo(API));
    expect(screen.getAllByText('registry.example.com')).toHaveLength(2);
    expect(screen.getByText('nginx')).toBeInTheDocument();
    expect(screen.getByText('v2.14.0')).toBeInTheDocument();
    expect(screen.getByText(`${T.NEWEST}, ${T.RUNNING(2, 74)}`)).toBeInTheDocument();
    expect(screen.getByText(`${T.NEWEST}, ${T.RUNNING(1, 0)}`)).toBeInTheDocument();
    expect(screen.getByText(T.NOT_RUNNING)).toBeInTheDocument();
    expect(screen.getByText(IMAGE_DETAIL_TEXTS.BEHIND(2))).toBeInTheDocument();
    expect(screen.getByText(IMAGE_DETAIL_TEXTS.NEWEST)).toBeInTheDocument();
    expect(screen.getByText(T.NO_APPLICATION)).toBeInTheDocument();
    expect(screen.getByText('90%')).toBeInTheDocument();
    expect(screen.getByTitle(T.MEMORY_TITLE('230 MiB', '256 MiB'))).toBeInTheDocument();
    expect(screen.getByText('regcred')).toBeInTheDocument();
    expect(screen.getAllByText(T.PUBLIC)).toHaveLength(2);
    expect(screen.getByLabelText(T.HEALTH_LABEL(87))).toBeInTheDocument();
    expect(screen.getByRole('button', { name: CARD_MORE_TEXT(22) })).toHaveTextContent('+22');

    await user.hover(screen.getByText('team/payments-api'));
    await user.unhover(screen.getByText('team/payments-api'));
    await user.click(screen.getAllByRole('link', { name: 'Checkout' })[0]);

    expect(currentLocation()).toBe('/applications/checkout');
  });

  it.each([
    [
      'a click',
      async (user: ReturnType<typeof renderApp>['user']) => {
        await user.click(screen.getByText('team/billing-worker'));
      },
    ],
    [
      'Enter',
      async (user: ReturnType<typeof renderApp>['user']) => {
        (await card(repo(WORKER))).focus();
        await user.keyboard('{Enter}');
      },
    ],
  ])('opens a repository from its card with %s', async (_how, open) => {
    const { user } = await renderPage();
    await card(repo(WORKER));

    await open(user);

    expect(currentLocation()).toBe('/inventory/repository?name=billing-worker');
  });

  it('opens a repository from the space beside its application pills', async () => {
    signIn();
    const { user } = await renderPage(buildImageInventory(WITH_APPS));
    await card(repo(API));
    const [pill] = screen.getAllByRole('link', { name: 'Checkout' });
    const pillRow = screen.getAllByRole('none').findLast((box) => box.contains(pill));

    await user.click(pillRow as HTMLElement);

    expect(currentLocation()).toMatch(/^\/inventory\/repository\?name=/);
  });

  it('counts the running versions on a card whose tags give no order', async () => {
    signIn();
    await renderPage(buildImageInventory([buildRepositorySummary({ running: 2 })]));

    expect(await screen.findByText(T.RUNNING(2))).toBeInTheDocument();
    expect(screen.queryByText(IMAGE_DETAIL_TEXTS.NEWEST)).not.toBeInTheDocument();
  });

  it('says when no card matches the search', async () => {
    const { user } = await renderPage();
    await card(repo(API));

    await searchList(user, T.SEARCH_PLACEHOLDER, 'nothing-matches');

    expect(await screen.findByText(T.NO_MATCH)).toBeInTheDocument();
  });

  it('switches to the table and back, saving each choice on the user record', async () => {
    const account = signIn({ settings: { timezone: 'UTC' } });
    const { get, patch } = userEndpoints(account.id);
    const read = mockEndpoint('exporter', get, {
      data: { ...account, settings: SERVER_SETTINGS } as never,
    });
    const save = mockEndpoint('exporter', patch, {
      data: { ...account, settings: { ...SERVER_SETTINGS, imagesView: 'ledger' } } as never,
    });
    const { user } = await renderPage();
    await card(repo(API));

    await clickButton(user, T.VIEW.TO_LEDGER);

    expect(await screen.findByRole('table')).toBeInTheDocument();
    await waitFor(() => expect(save.calls).toHaveLength(1));
    expect(read.calls).toHaveLength(1);
    expect(save.calls[0].body).toEqual({ settings: { ...SERVER_SETTINGS, imagesView: 'ledger' } });

    await clickButton(user, T.VIEW.TO_PACKAGES);

    expect(await card(repo(API))).toBeInTheDocument();
    await waitFor(() => expect(save.calls).toHaveLength(2));
    expect(save.calls[1].body).toEqual({
      settings: { ...SERVER_SETTINGS, imagesView: 'packages' },
    });
  });

  it('goes back to the saved view and says so when the save fails', async () => {
    const account = signIn();
    const { get, patch } = userEndpoints(account.id);
    mockEndpoint('exporter', get, { data: account as never });
    mockServerError('exporter', patch);
    const { user } = await renderPage();
    await card(repo(API));

    await clickButton(user, T.VIEW.TO_LEDGER);

    expect(await screen.findByText(T.SAVE_VIEW_FAILED)).toBeInTheDocument();
    expect(await card(repo(API))).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('sends only the last of quick choices, and an overtaken failure changes nothing', async () => {
    const account = signIn();
    const { get, patch } = userEndpoints(account.id);
    const held = mockHeldEndpoint('exporter', get, { data: account as never }, { status: 500 });
    const { user } = await renderPage();
    await card(repo(API));

    await clickButton(user, T.VIEW.TO_LEDGER);
    await waitFor(() => expect(held.calls).toHaveLength(1));
    await clickButton(user, T.VIEW.TO_PACKAGES);
    await clickButton(user, T.VIEW.TO_LEDGER);
    mockEndpoint('exporter', get, { data: account as never });
    const save = mockEndpoint('exporter', patch, { data: account as never });
    held.release();

    await waitFor(() => expect(save.calls).toHaveLength(1));
    expect(save.calls[0].body).toEqual({ settings: { ...account.settings, imagesView: 'ledger' } });
    expect(screen.getByRole('table')).toBeInTheDocument();
    expect(screen.queryByText(T.SAVE_VIEW_FAILED)).not.toBeInTheDocument();
  });

  it('switches without saving when no user is stored', async () => {
    const { user } = await renderPage();
    await card(repo(API));

    await clickButton(user, T.VIEW.TO_LEDGER);

    expect(await screen.findByRole('table')).toBeInTheDocument();
  });
});
