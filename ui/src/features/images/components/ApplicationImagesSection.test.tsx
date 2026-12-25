import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Endpoints } from '../../../constants';
import { DATA_VIEW_ERROR_CONSTANTS } from '../../../components/shared/dataViewError.constants';
import { NO_PERMISSION_CONSTANTS } from '../../../components/shared/noPermission.constants';
import {
  clickButton,
  currentLocation,
  mockEndpoint,
  mockServerError,
  renderApp,
  seedWithoutScope,
  setLayoutWidth,
} from '../../../test';
import {
  buildApplicationContainer,
  buildApplicationImages,
  buildScanSummary,
  buildScanTotals,
} from '../../../test/factories/images';
import { APP_IMAGES_TEXTS as T, IMAGE_DETAIL_TEXTS } from '../constants/images';
import { SCAN_TEXTS } from '../constants/scan';
import { shortDigest } from '../utils/images';
import ApplicationImagesSection from './ApplicationImagesSection';

const renderSection = (status = 200) => {
  const containers = [
    buildApplicationContainer({ name: 'web', container: 'app', tag: '1.4.2', pods: 3 }),
    buildApplicationContainer({ name: 'web', container: 'migrate', init: true, tag: '' }),
  ];
  const read = mockEndpoint(
    'discovery',
    Endpoints.IMAGES.APPLICATION,
    status === 200 ? { data: buildApplicationImages(containers) as never } : { message: 'no' },
    { status },
  );
  return { ...renderApp(<ApplicationImagesSection application="storefront" />), read, containers };
};

const bodyRows = async () => (await screen.findAllByRole('row')).slice(1);

describe('ApplicationImagesSection', () => {
  it('lists the image of each container, linked to its repository', async () => {
    const { user, read, containers } = renderSection();

    const [app, init] = await bodyRows();
    expect(read.calls[0].url.searchParams.get('name')).toBe('storefront');
    expect(
      within(app)
        .getAllByRole('cell')
        .map((cell) => cell.textContent),
    ).toEqual([
      'payments/deployment/web',
      'app',
      '1.4.2',
      expect.stringContaining(shortDigest(containers[0].digest)),
      '3',
    ]);
    // An init container shows the pill alone, with its name on hover.
    expect(within(init).getAllByRole('cell')[1]).toHaveTextContent(new RegExp(`^${T.INIT}$`));
    expect(within(init).getByTitle('migrate')).toHaveTextContent(T.INIT);
    expect(within(init).getByText(IMAGE_DETAIL_TEXTS.NO_TAG)).toBeInTheDocument();

    await user.click(within(app).getByRole('link', { name: '1.4.2' }));

    expect(currentLocation()).toBe('/inventory/repository?name=checkout');
  });

  it('adds the scan result of each container while scanning is on', async () => {
    setLayoutWidth(1920);
    const containers = [
      buildApplicationContainer({
        scan: buildScanSummary({ findings: buildScanTotals({ high: 3 }, { high: 1 }) }),
      }),
      buildApplicationContainer({ init: true }),
    ];
    mockEndpoint('discovery', Endpoints.IMAGES.APPLICATION, {
      data: {
        ...buildApplicationImages(containers),
        scanning: { available: true, enabled: true },
      } as never,
    });
    renderApp(<ApplicationImagesSection application="storefront" />);

    const [scanned, pending] = await bodyRows();
    expect(
      screen.getByRole('columnheader', { name: T.COLUMNS.VULNERABILITIES }),
    ).toBeInTheDocument();
    expect(
      within(scanned).getByText(SCAN_TEXTS.COUNT(3, SCAN_TEXTS.SEVERITY.HIGH)),
    ).toBeInTheDocument();
    expect(within(scanned).getByText(SCAN_TEXTS.TOTAL(3, 1))).toBeInTheDocument();
    expect(within(pending).getByText(SCAN_TEXTS.PENDING)).toBeInTheDocument();
  });

  it('drops the digest and pods columns when the card is narrow', async () => {
    setLayoutWidth(600);
    renderSection();

    await bodyRows();
    expect(screen.getAllByRole('columnheader').map((th) => th.textContent)).toEqual([
      T.COLUMNS.WORKLOAD,
      T.COLUMNS.CONTAINER,
      T.COLUMNS.TAG,
    ]);
  });

  it('says so for an application the inventory does not know', async () => {
    renderSection(404);

    expect(await screen.findByText(T.EMPTY)).toBeInTheDocument();
  });

  it('shows the failure and reads again on retry', async () => {
    mockServerError('discovery', Endpoints.IMAGES.APPLICATION);
    const { user } = renderApp(<ApplicationImagesSection application="storefront" />);
    expect(await screen.findByText(T.LOAD_FAILED)).toBeInTheDocument();
    mockEndpoint('discovery', Endpoints.IMAGES.APPLICATION, {
      data: buildApplicationImages([]) as never,
    });

    await clickButton(user, DATA_VIEW_ERROR_CONSTANTS.LABELS.RETRY_BUTTON);

    expect(await screen.findByText(T.EMPTY)).toBeInTheDocument();
  });

  it('shows the lock in its place and asks nothing without images read', async () => {
    const read = mockEndpoint('discovery', Endpoints.IMAGES.APPLICATION, {
      data: buildApplicationImages([]) as never,
    });
    renderApp(<ApplicationImagesSection application="storefront" />, {
      seed: seedWithoutScope('images'),
    });

    expect(await screen.findByText(T.TITLE)).toBeInTheDocument();
    expect(screen.getByText(NO_PERMISSION_CONSTANTS.LABELS.EMPTY_TITLE)).toBeInTheDocument();
    expect(read.calls).toHaveLength(0);
  });
});
