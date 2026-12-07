import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { APP_ROUTES, Endpoints, EMPTY_VALUE } from '../../../constants';
import { DATA_VIEW_ERROR_CONSTANTS } from '../../../components/shared/dataViewError.constants';
import {
  clickButton,
  currentLocation,
  mockEndpoint,
  mockHeldEndpoint,
  mockServerError,
  renderApp,
  setLayoutWidth,
} from '../../../test';
import {
  buildDigestEvent,
  buildImageRepository,
  buildImageVersion,
  buildWorkloadRef,
  digestOf,
} from '../../../test/factories/images';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_TEXTS } from '../constants/images';
import type { ImageRepository } from '../models/images';
import { shortDigest } from '../utils/images';
import ImageDetailPage from './ImageDetailPage';

const C = T.COLUMNS;
const NAME = 'registry.example.com/team/checkout';
const REFUSAL = 'name is not a normalized repository';
const ROUTE = `${APP_ROUTES.IMAGE_DETAILS}?name=${encodeURIComponent(NAME)}`;

const renderDetail = (repository: ImageRepository | null, status = 200) => {
  const read = mockEndpoint(
    'discovery',
    Endpoints.IMAGES.REPOSITORY,
    repository ? { data: repository as never } : { message: REFUSAL },
    { status },
  );
  return { ...renderApp(<ImageDetailPage />, { route: ROUTE }), read };
};

const tableOf = async (title: string): Promise<HTMLElement> => {
  const section = await screen.findByRole('region', { name: title });
  return within(section).getByRole('table');
};

const bodyRows = (table: HTMLElement) => within(table).getAllByRole('row').slice(1);

describe('ImageDetailPage', () => {
  it('lists the versions in the order discovery sent, with no order note', async () => {
    const versions = [buildImageVersion({ tags: ['1.27'] }), buildImageVersion({ tags: ['1.25'] })];
    const { read } = renderDetail(buildImageRepository({ versions }));

    const rows = bodyRows(await tableOf(T.VERSIONS_TITLE));
    expect(rows.map((row) => within(row).getAllByRole('cell')[0].textContent)).toEqual([
      '1.27',
      '1.25',
    ]);
    expect(screen.queryByText(T.ORDER_UNKNOWN)).not.toBeInTheDocument();
    expect(read.calls[0].url.searchParams.get('name')).toBe(NAME);
  });

  it('says the order is unknown when the tags share no version scheme', async () => {
    renderDetail(buildImageRepository({ orderKnown: false }));

    expect(await screen.findByText(T.ORDER_UNKNOWN)).toBeInTheDocument();
  });

  it('marks local, moved, untagged and stopped versions', async () => {
    const stopped = buildImageVersion({
      local: true,
      tagMoved: true,
      tags: [],
      running: false,
      workloads: [],
      workloadsTotal: 0,
    });
    renderDetail(buildImageRepository({ versions: [stopped] }));

    const [row] = bodyRows(await tableOf(T.VERSIONS_TITLE));
    expect(within(row).getByText(T.LOCAL)).toBeInTheDocument();
    expect(within(row).getByText(IMAGES_TEXTS.TAG_MOVED)).toBeInTheDocument();
    expect(within(row).getByText(T.NO_TAG)).toBeInTheDocument();
    expect(within(row).queryByText(T.RUNNING)).not.toBeInTheDocument();
    expect(within(row).queryByText(/payments\//)).not.toBeInTheDocument();
    expect(within(row).getByText(shortDigest(stopped.digest))).toHaveAttribute(
      'title',
      stopped.digest,
    );
  });

  it('names the first workload and puts the rest, and what the record left out, in its tooltip', async () => {
    const workloads = [buildWorkloadRef({ name: 'api' }), buildWorkloadRef({ name: 'worker' })];
    renderDetail(
      buildImageRepository({ versions: [buildImageVersion({ workloads, workloadsTotal: 25 })] }),
    );

    const [row] = bodyRows(await tableOf(T.VERSIONS_TITLE));
    expect(within(row).getByText(T.RUNNING)).toBeInTheDocument();
    expect(within(row).getByText('payments/deployment/api (app)')).toBeInTheDocument();
    expect(
      within(row).getByRole('button', {
        name: `payments/deployment/worker (app), ${T.WORKLOADS_MORE(23)}`,
      }),
    ).toHaveTextContent('+24');
  });

  // The widths each table gets at 1440px with the sidebar open, at 1280px, and at 1024px.
  const H = T.HISTORY_COLUMNS;
  it.each([
    [
      T.VERSIONS_TITLE,
      1084,
      [C.TAGS, C.DIGEST, C.LAST_SEEN, C.FIRST_SEEN, C.PODS, C.RESTARTS, C.OOM_KILLS, C.WORKLOADS],
    ],
    [
      T.VERSIONS_TITLE,
      924,
      [C.TAGS, C.DIGEST, C.LAST_SEEN, C.PODS, C.RESTARTS, C.OOM_KILLS, C.WORKLOADS],
    ],
    [T.VERSIONS_TITLE, 668, [C.TAGS, C.DIGEST, C.LAST_SEEN, C.WORKLOADS]],
    [T.HISTORY_TITLE, 1084, [H.WHEN, H.WORKLOAD, H.CONTAINER, H.TAG, H.FROM, H.TO, H.TAG_MOVED]],
    [T.HISTORY_TITLE, 924, [H.WHEN, H.WORKLOAD, H.TAG, H.FROM, H.TO, H.TAG_MOVED]],
    [T.HISTORY_TITLE, 668, [H.WHEN, H.WORKLOAD, H.TO, H.TAG_MOVED]],
  ])(
    'fits %s in %ipx, dropping the least important columns first',
    async (title, width, headers) => {
      setLayoutWidth(width);
      renderDetail(
        buildImageRepository({ versions: [buildImageVersion()], history: [buildDigestEvent()] }),
      );

      const table = await tableOf(title);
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
    renderDetail(buildImageRepository({ history }));

    const [moved, untagged] = bodyRows(await tableOf(T.HISTORY_TITLE));
    expect(within(moved).getByText(IMAGES_TEXTS.TAG_MOVED)).toBeInTheDocument();
    expect(within(moved).getByText(shortDigest(digestOf(2)))).toBeInTheDocument();
    expect(within(untagged).getByText('payments/deployment/worker')).toBeInTheDocument();
    expect(within(untagged).getByText(EMPTY_VALUE)).toBeInTheDocument();
  });

  it('says when no digest change is recorded', async () => {
    renderDetail(buildImageRepository({ history: [] }));

    expect(await screen.findByText(T.HISTORY_EMPTY)).toBeInTheDocument();
  });

  it('copies the full digest', async () => {
    const version = buildImageVersion();
    const { user } = renderDetail(buildImageRepository({ versions: [version] }));

    await clickButton(user, T.COPY_LABEL(version.digest));

    expect(await screen.findByText(T.COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(version.digest);
  });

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

    expect(await screen.findByRole('heading', { name: T.VERSIONS_TITLE })).toBeInTheDocument();
  });

  it('goes back to the list from its breadcrumb', async () => {
    const { user } = renderDetail(buildImageRepository());
    await screen.findByRole('heading', { name: T.VERSIONS_TITLE });

    await user.click(screen.getByText(IMAGES_TEXTS.TITLE));

    await waitFor(() => expect(currentLocation()).toBe(APP_ROUTES.IMAGES));
  });

  it("says so when the digest can't be copied", async () => {
    const version = buildImageVersion();
    const { user } = renderDetail(buildImageRepository({ versions: [version] }));
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));

    await clickButton(user, T.COPY_LABEL(version.digest));

    expect(await screen.findByText(T.COPY_FAILED)).toBeInTheDocument();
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
