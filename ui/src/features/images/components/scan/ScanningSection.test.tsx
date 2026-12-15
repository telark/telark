import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Endpoints } from '../../../../constants';
import {
  clickButton,
  mockEndpoint,
  mockServerError,
  permissionsSeed,
  renderApp,
  type StoreSeed,
} from '../../../../test';
import { buildImageInventory } from '../../../../test/factories/images';
import { SCAN_TEXTS } from '../../constants/scan';
import type { ScanningStatus } from '../../models/scan';
import ScanningSection from './ScanningSection';

const T = SCAN_TEXTS.SETTINGS;
const STORED = { enabled: true, rescanIntervalHours: 36, skipRegistries: ['old.example.com'] };
const READY: ScanningStatus = {
  available: true,
  enabled: true,
  database: { engine: 'x', dbState: 'timeout', dbUpdatedAt: 0, dbCheckedAt: 1, versions: 3 },
};

const renderSection = (
  scanning: ScanningStatus = READY,
  stored: Partial<typeof STORED> | undefined = STORED,
  seed: StoreSeed = permissionsSeed(),
) => {
  mockEndpoint('discovery', Endpoints.IMAGES.LIST, {
    data: buildImageInventory([], { scanning }) as never,
  });
  mockEndpoint('exporter', Endpoints.GLOBALCONFIG.GET, {
    data: { images: { scanning: stored } } as never,
  });
  const save = mockEndpoint('exporter', Endpoints.GLOBALCONFIG.PATCH, { ok: true });
  const globalconfig = {
    initialized: true,
    loading: false,
    error: null,
    data: { images: { scanning: stored } },
    lastFetchedAt: 1,
  };
  return {
    ...renderApp(<ScanningSection />, { seed: { ...seed, globalconfig } as StoreSeed }),
    save,
  };
};
const toggle = () => screen.findByRole('switch', { name: T.ENABLED });
const saveButton = () => screen.getByRole('button', { name: T.SAVE });

describe('scanning settings', () => {
  it('shows the stored values and the state of the database', async () => {
    renderSection();

    expect(await toggle()).toBeChecked();
    expect(screen.getByText(T.HOURS(36))).toBeInTheDocument();
    expect(screen.getByText('old.example.com')).toBeInTheDocument();
    expect(screen.getByText(T.NO_DATABASE, { exact: false })).toBeInTheDocument();
    expect(screen.getByText(T.FIRST_DB_FAILED(SCAN_TEXTS.REASONS.timeout))).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();
  });

  it('saves a new skipped registry with the other values', async () => {
    const { user, save } = renderSection();
    await toggle();

    await user.type(screen.getByRole('combobox', { name: T.SKIP }), 'New.example.com:5000{Enter}');
    await clickButton(user, T.SAVE);

    expect(await screen.findByText(T.SAVED)).toBeInTheDocument();
    expect(save.calls[0].body).toEqual({
      images: {
        scanning: { ...STORED, skipRegistries: ['old.example.com', 'new.example.com:5000'] },
      },
    });
  });

  it('sends only the switch when scanning goes off', async () => {
    const { user, save } = renderSection();

    await user.click(await toggle());
    expect(screen.queryByText(T.INTERVAL)).not.toBeInTheDocument();
    await clickButton(user, T.SAVE);

    await waitFor(() => expect(save.calls).toHaveLength(1));
    expect(save.calls[0].body).toEqual({ images: { scanning: { enabled: false } } });
  });

  it('refuses a registry that is not a host', async () => {
    const { user } = renderSection();
    await toggle();

    await user.type(screen.getByRole('combobox', { name: T.SKIP }), 'https://bad{Enter}');

    expect(await screen.findByText(T.SKIP_INVALID('https://bad'))).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();
  });

  it('says when the save fails', async () => {
    const { user } = renderSection();
    await user.click(await toggle());
    mockServerError('exporter', Endpoints.GLOBALCONFIG.PATCH);

    await clickButton(user, T.SAVE);

    expect(await screen.findByText(T.SAVE_FAILED)).toBeInTheDocument();
  });

  it('is read-only for a role that denies image settings', async () => {
    renderSection(READY, undefined, permissionsSeed('Owner', ['settings.editimagesettings.deny']));

    expect(await toggle()).toBeDisabled();
    expect(screen.getByRole('combobox', { name: T.SKIP })).toBeDisabled();
    expect(saveButton()).toBeDisabled();
  });

  it('offers the install commands, the CLI first, without the scanner', async () => {
    const { user } = renderSection({ available: false, enabled: false });

    const block = await screen.findByRole('group', { name: T.INSTALL });
    expect(block).toHaveTextContent(T.CLI);
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Helm' }));
    expect(block).toHaveTextContent('services.scanner.enabled=true');
  });

  it('says when the state fails to load', async () => {
    mockServerError('discovery', Endpoints.IMAGES.LIST);
    renderApp(<ScanningSection />);

    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
});
