import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Endpoints, HTTP_HEADERS } from '../../../../constants';
import {
  clickButton,
  mockEndpoint,
  permissionsSeed,
  renderApp,
  type StoreSeed,
} from '../../../../test';
import { captureDownloads } from '../../../../test/helpers/downloads';
import { ACTION_PERMISSIONS } from '../../../auth/hooks';
import { APPLICATIONS_UI } from '../../constants/texts';
import type { ApplicationSnapshotSummary } from '../../models';
import ApplicationSnapshotRow from './ApplicationSnapshotRow';

const UI = APPLICATIONS_UI.SECTIONS.SNAPSHOTS;
const SNAPSHOT: ApplicationSnapshotSummary = {
  id: 'snap-checkout',
  scope: 'apps',
  namespace: 'payments',
  generation: 4,
  size: '12 KB',
  consumed: '12 KB',
};
const MANIFEST = Endpoints.SNAPSHOTS.GET_MANIFEST(SNAPSHOT.id);

const renderRow = (
  snapshot: ApplicationSnapshotSummary = SNAPSHOT,
  seed: StoreSeed = permissionsSeed(),
) =>
  renderApp(
    <ApplicationSnapshotRow
      snapshot={snapshot}
      showMarginBottom={false}
      onViewManifest={vi.fn()}
    />,
    { seed },
  );

const chooseFormat = async (user: ReturnType<typeof renderRow>['user'], format: string) => {
  await clickButton(user, UI.DOWNLOAD);
  await user.click(await screen.findByRole('menuitem', { name: format }));
};

describe('snapshot row download', () => {
  it.each([
    ['JSON', 'application/json', 'snap-checkout-G4-snapshot.json'],
    ['YAML', 'application/yaml', 'snap-checkout-G4-snapshot.yaml'],
  ])('saves the %s file under the name the exporter gives it', async (format, accept, filename) => {
    const downloads = captureDownloads();
    const manifest = mockEndpoint(
      'exporter',
      MANIFEST,
      {},
      {
        headers: { 'Content-Disposition': `attachment; filename="${filename}"` },
      },
    );
    const { user } = renderRow();

    await chooseFormat(user, format);

    await waitFor(() => expect(downloads).toEqual([filename]));
    expect(manifest.calls[0].headers.get(HTTP_HEADERS.STANDARD.ACCEPT)).toBe(accept);
    expect(manifest.calls[0].url.searchParams.get('namespace')).toBe(SNAPSHOT.namespace);
    expect(manifest.calls[0].url.searchParams.get('generation')).toBe(String(SNAPSHOT.generation));
  });

  it.each([
    [500, UI.DOWNLOAD_ERROR],
    [404, UI.DOWNLOAD_MISSING],
  ])('says so when the exporter answers %i', async (status, text) => {
    const downloads = captureDownloads();
    mockEndpoint('exporter', MANIFEST, {}, { status });
    const { user } = renderRow();

    await chooseFormat(user, 'JSON');

    expect(await screen.findByText(text)).toBeInTheDocument();
    expect(downloads).toEqual([]);
  });

  it('is disabled for a snapshot that is no longer stored', () => {
    renderRow({ ...SNAPSHOT, unavailable: true });

    expect(screen.getByRole('button', { name: new RegExp(UI.DOWNLOAD) })).toBeDisabled();
  });

  it('is disabled without permission to view manifests', () => {
    renderRow(
      SNAPSHOT,
      permissionsSeed('Owner', [ACTION_PERMISSIONS.applications.viewSnapshotManifest.deny]),
    );

    expect(screen.getByRole('button', { name: new RegExp(UI.DOWNLOAD) })).toBeDisabled();
  });
});
