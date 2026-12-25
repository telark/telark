import { screen } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { Endpoints, SLIDE_OUT } from '../../../../constants';
import { clickButton, mockEndpoint, permissionsSeed, type StoreSeed } from '../../../../test';
import { buildApplicationSnapshot } from '../../../../test/factories/applications';
import { renderManagePanel } from '../../../../test/helpers/managePanel';
import { APPLICATIONS_UI } from '../../constants/texts';
import ManageSnapshotsPanel from './ManageSnapshotsPanel';

const UI = APPLICATIONS_UI.SECTIONS.SNAPSHOTS;
const [OLDER, NEWER] = [
  buildApplicationSnapshot({ id: 'snap-older', generation: 3 }),
  buildApplicationSnapshot({ id: 'snap-newer', generation: 4 }),
];

const renderPanel = (
  detailSnapshots = [OLDER, NEWER],
  { seed = permissionsSeed() as StoreSeed } = {},
) => renderManagePanel(ManageSnapshotsPanel, { detailSnapshots }, seed);

const openRow = async () => screen.findAllByRole('button', { name: UI.VIEW_MANIFEST });

describe('manage snapshots panel', () => {
  it('lists snapshots newest first', async () => {
    renderPanel();

    const generations = await screen.findAllByText(new RegExp(String.raw`^${UI.GENERATION} \d+$`));
    expect(generations[0]).toHaveTextContent(`${UI.GENERATION} ${NEWER.generation}`);
  });

  it('widens and narrows again from its header', async () => {
    const { user } = renderPanel();

    await clickButton(user, SLIDE_OUT.EXPAND_TOOLTIP);
    await clickButton(user, SLIDE_OUT.COLLAPSE_TOOLTIP);

    expect(
      await screen.findByRole('button', { name: SLIDE_OUT.EXPAND_TOOLTIP }),
    ).toBeInTheDocument();
  });

  it('shows an empty state with nothing to list', async () => {
    renderPanel([]);

    expect(await screen.findByText(UI.EMPTY_TITLE)).toBeInTheDocument();
  });

  it('shows the error when the list could not be read', async () => {
    renderPanel([], {
      seed: { ...permissionsSeed(), applications: { snapshotsError: 'Exporter is down' } },
    });

    expect(await screen.findByText('Exporter is down')).toBeInTheDocument();
  });

  it('opens a manifest and comes back to the list', async () => {
    const manifest = mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(NEWER.id), {
      metadata: { name: 'checkout' },
    });
    const { user } = renderPanel();

    await user.click((await openRow())[0]);

    expect(await screen.findByText(/checkout/)).toBeInTheDocument();
    expect(manifest.calls[0].url.searchParams.get('generation')).toBe(String(NEWER.generation));
    await clickButton(user, UI.MANIFEST_BACK);
    expect(await screen.findAllByRole('button', { name: UI.VIEW_MANIFEST })).toHaveLength(2);
  });

  it.each([
    [404, UI.MANIFEST_NOT_FOUND_TITLE],
    [500, UI.MANIFEST_ERROR_TITLE],
  ])('explains a manifest that answers %i', async (status, title) => {
    mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(NEWER.id), {}, { status });
    const { user } = renderPanel();

    await user.click((await openRow())[0]);

    expect(await screen.findByText(title)).toBeInTheDocument();
  });

  describe('compare', () => {
    const selectBoth = async (user: UserEvent) => {
      await clickButton(user, UI.COMPARE);
      for (const box of await screen.findAllByRole('checkbox')) await user.click(box);
      await clickButton(user, UI.COMPARE);
    };

    const deployment = (replicas: number) => ({
      kind: 'Deployment',
      metadata: { name: 'checkout' },
      spec: { replicas },
    });

    it.each([
      ['summarizes what changed', deployment(2), deployment(3), 200, UI.COMPARE_STAT_CHANGES],
      [
        'says two snapshots are identical',
        deployment(2),
        deployment(2),
        200,
        UI.COMPARE_IDENTICAL_TITLE,
      ],
      ['offers a retry when a manifest cannot be read', {}, {}, 500, UI.COMPARE_ERROR_TITLE],
    ])('%s', async (_label, older, newer, status, title) => {
      mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(OLDER.id), older, { status });
      mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(NEWER.id), newer, { status });
      const { user } = renderPanel();

      await selectBoth(user);

      expect(await screen.findByText(title)).toBeInTheDocument();
    });

    it('shows a changed list as its JSON on both sides', async () => {
      const withPorts = (ports: number[]) => ({ ...deployment(2), spec: { replicas: 2, ports } });
      mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(OLDER.id), withPorts([80]));
      mockEndpoint('exporter', Endpoints.SNAPSHOTS.GET_MANIFEST(NEWER.id), withPorts([80, 443]));
      const { user } = renderPanel();

      await selectBoth(user);

      expect(await screen.findByText('[80,443]')).toBeInTheDocument();
      expect(screen.getByText('[80]')).toBeInTheDocument();
    });

    it('does not offer compare with a single snapshot', async () => {
      renderPanel([NEWER]);

      await openRow();
      expect(
        screen.queryByRole('button', { name: new RegExp(UI.COMPARE) }),
      ).not.toBeInTheDocument();
    });
  });
});
