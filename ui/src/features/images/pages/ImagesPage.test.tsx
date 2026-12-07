import { act, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import {
  BUTTON_TEXTS,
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
} from '../../../test';
import { applyFilters, filterChipLabels } from '../../../test/helpers/filterPanel';
import { signIn } from '../../../test/helpers/session';
import { findPanel } from '../../../test/helpers/panel';
import {
  buildImageInventory,
  buildImageRepository,
  buildRepositorySummary,
} from '../../../test/factories/images';
import { IMAGES_CONFIG, IMAGES_TEXTS as T } from '../constants/images';
import type { ImageInventory } from '../models/images';
import ImagesPage from './ImagesPage';

const API = 'payments-api';
const WORKER = 'billing-worker';
const repo = (name: string) => `registry.example.com/team/${name}`;
const ROWS = [
  buildRepositorySummary({ repository: repo(WORKER), pods: 5, namespaces: ['billing'] }),
  buildRepositorySummary({
    repository: repo(API),
    pods: 1,
    namespaces: ['payments'],
    tagMoved: true,
    tags: ['1.0', '1.1', '1.2', '1.3'],
  }),
];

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

const rowNames = (): string[] =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map((row) => within(row).getAllByRole('cell')[0].textContent ?? '');

describe('ImagesPage', () => {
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

    expect(await screen.findByText(repo(API))).toBeInTheDocument();
    expect(rowNames()).toEqual([repo(WORKER), repo(API)]);
    expect(screen.getByRole('columnheader', { name: T.COLUMNS.RESTARTS })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: T.COLUMNS.OOM_KILLS })).toBeInTheDocument();
    const api = screen.getByRole('row', { name: new RegExp(API) });
    expect(within(api).getByText(T.TAG_MOVED)).toBeInTheDocument();
    expect(within(api).getByRole('button', { name: '1.3' })).toBeInTheDocument();
    expect(screen.queryByText(T.TRUNCATED)).not.toBeInTheDocument();
  });

  it('warns when the inventory was cut at its limit', async () => {
    await renderPage(buildImageInventory(ROWS, { truncated: true }));

    expect(await screen.findByText(T.TRUNCATED)).toBeInTheDocument();
  });

  it.each([
    [T.COLUMNS.PODS, [repo(API), repo(WORKER)]],
    [T.COLUMNS.TAG_MOVED, [repo(WORKER), repo(API)]],
  ])('sorts the loaded set by %s locally and marks the header', async (column, order) => {
    const { user, list } = await renderPage();
    await screen.findByText(repo(API));

    const header = screen.getByRole('columnheader', { name: column });
    await user.click(within(header).getByRole('button'));

    expect(header).toHaveAttribute('aria-sort', 'ascending');
    expect(rowNames()).toEqual(order);
    expect(list.calls).toHaveLength(1);
    expect([...list.calls[0].url.searchParams.keys()]).toEqual([]);
  });

  it('shows a dash for a repository with no tag and no change yet', async () => {
    await renderPage(buildImageInventory([buildRepositorySummary({ tags: [], lastChangedAt: 0 })]));

    const [row] = (await screen.findAllByRole('row')).slice(1);
    expect(within(row).getAllByText(EMPTY_VALUE)).toHaveLength(2);
  });

  it('pages the set and changes the page size', async () => {
    const rows = Array.from({ length: IMAGES_CONFIG.PAGE_SIZE + 5 }, () =>
      buildRepositorySummary(),
    );
    const { user } = await renderPage(buildImageInventory(rows));
    await screen.findByText(rows[0].repository);
    expect(rowNames()).toHaveLength(IMAGES_CONFIG.PAGE_SIZE);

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
    await screen.findByText(repo(API));
    await applyFilters(user, { [T.FILTER.BY_NAMESPACE]: 'billing' });
    if (inPanel) await clickButton(user, FILTER_PANEL.TITLE);

    await clickButton(user, button);

    await waitFor(() => expect(rowNames()).toHaveLength(2));
  });

  it('closes the filter panel without applying anything', async () => {
    const { user } = await renderPage();
    await screen.findByText(repo(API));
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
    await screen.findByText(repo(API));

    await applyFilters(user, filters);

    await waitFor(() => expect(rowNames()).toEqual(shown));
    expect(filterChipLabels()).toEqual([chip]);
  });

  it('searches the repositories', async () => {
    const { user } = await renderPage();
    await screen.findByText(repo(API));

    await searchList(user, T.SEARCH_PLACEHOLDER, API);

    await waitFor(() => expect(rowNames()).toEqual([repo(API)]));
  });

  it('shows every row again when its filter chip is removed', async () => {
    const { user } = await renderPage();
    await screen.findByText(repo(API));
    await applyFilters(user, { [T.FILTER.BY_NAMESPACE]: 'billing' });

    await user.click(screen.getByRole('button', { name: LIST_TOOLBAR.REMOVE_CHIP_LABEL }));

    await waitFor(() => expect(rowNames()).toHaveLength(2));
  });

  it('keeps the page on a 304 and sends the last ETag', async () => {
    await renderPage();
    await screen.findByText(repo(API));
    const poll = mockEndpoint('discovery', Endpoints.IMAGES.LIST, {}, { status: 304 });

    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    await waitFor(() => expect(poll.calls).toHaveLength(1));
    expect(poll.calls[0].headers.get(HTTP_HEADERS.STANDARD.IF_NONE_MATCH)).toBe('tag-1');
    expect(screen.getByText(repo(API))).toBeInTheDocument();
  });

  it('keeps the shown inventory when a later poll fails', async () => {
    await renderPage();
    await screen.findByText(repo(API));
    const poll = mockServerError('discovery', Endpoints.IMAGES.LIST);

    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });

    await waitFor(() => expect(poll.calls).toHaveLength(1));
    expect(screen.getByText(repo(API))).toBeInTheDocument();
  });

  it('shows the failure, then the list after a retry', async () => {
    mockServerError('discovery', Endpoints.IMAGES.LIST);
    const { user } = renderApp(<ImagesPage />);

    expect(
      await screen.findByText(DATA_VIEW_ERROR_CONSTANTS.LABELS.DEFAULT_TITLE),
    ).toBeInTheDocument();
    mockInventory(buildImageInventory(ROWS));
    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await screen.findByText(repo(API))).toBeInTheDocument();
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

    expect(currentLocation()).toBe(`/images/repository?name=${encodeURIComponent(repo(API))}`);
  });

  it("opens a tag list's tooltip without opening the row", async () => {
    const { user } = await renderPage();
    await screen.findByText(repo(API));

    await user.click(screen.getByRole('button', { name: '1.3' }));

    expect(currentLocation()).toBe('/');
  });

  it('shows the no-access card and asks nothing without the images scope', async () => {
    signIn();
    const list = mockInventory(buildImageInventory(ROWS));
    renderApp(<AppRoutes />, { route: '/images', seed: seedWithoutScope('images') });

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
    ['list', '/images', repo(API)],
    ['detail', `/images/repository?name=${encodeURIComponent(repo(API))}`, 'History'],
  ])('opens the %s page from its route with the images scope', async (_page, route, text) => {
    signIn();
    mockInventory(buildImageInventory(ROWS));
    mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: buildImageRepository({ repository: repo(API) }) as never,
    });
    renderApp(<AppRoutes />, { route });

    expect(await screen.findByText(text)).toBeInTheDocument();
  });
});
