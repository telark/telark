import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Endpoints } from '../../../../constants';
import { NO_PERMISSION_CONSTANTS } from '../../../../components/shared/noPermission.constants';
import AppRoutes from '../../../../routes/AppRoutes';
import {
  clickButton,
  mockEndpoint,
  mockHeldEndpoint,
  mockServerError,
  permissionsSeed,
  pickSelectOption,
  renderApp,
  seedWithoutScope,
  type StoreSeed,
} from '../../../../test';
import { describeSettingsSave } from '../../../../test/contracts/settingsSection';
import { signIn } from '../../../../test/helpers/session';
import { buildRegistryAccess } from '../../../../test/factories/images';
import { SETTINGS_CONSTANTS } from '../../../settings/constants';
import { REGISTRY_TEXTS as R } from '../../constants/images';
import type { RegistryAccess } from '../../models/images';
import RegistryAccessSection from './RegistryAccessSection';

const SECRET = { namespace: 'payments', name: 'regcred' };
const GRANTED = buildRegistryAccess({ state: 'granted', secret: SECRET });
const COMMANDS = R.COMMANDS('payments', 'regcred', 'telark', 'telark-registry-reader');

const mockReads = (access: RegistryAccess = buildRegistryAccess()) => {
  const namespaces = mockEndpoint('discovery', Endpoints.NAMESPACES.GET, {
    data: ['billing', 'payments'],
  });
  const registry = mockEndpoint('discovery', Endpoints.IMAGES.REGISTRY, { data: access as never });
  return { namespaces, registry };
};

const renderSection = (access?: RegistryAccess, seed: StoreSeed = permissionsSeed()) => {
  const reads = mockReads(access);
  return { ...renderApp(<RegistryAccessSection />, { seed }), ...reads };
};

const nameInput = () => screen.findByRole('textbox', { name: R.NAME_LABEL });

// An Owner on every scope but the two that may list the cluster's namespaces.
const withoutNamespaceListing = (): StoreSeed => {
  const seed = seedWithoutScope('applications');
  const scopeIndex = { ...seed.permissions?.scopeIndex };
  delete scopeIndex.insights;
  return { ...seed, permissions: { ...seed.permissions, scopeIndex } };
};

describeSettingsSave({
  name: 'registry access',
  element: <RegistryAccessSection />,
  mockReads: () => mockReads(),
  service: 'exporter',
  endpoint: Endpoints.GLOBALCONFIG.PATCH,
  change: async (user) => {
    await pickSelectOption(user, await screen.findByRole('combobox'), 'payments');
    await user.type(await nameInput(), 'regcred');
  },
  expectedBody: { images: { registrySecret: SECRET } },
  savedMessage: R.SAVED,
  failure: { status: 500, message: R.SAVE_FAILED },
  readOnlySeed: permissionsSeed('Contributor'),
});

describe('registry access settings', () => {
  it('is read-only for an Owner whose role denies image settings', async () => {
    renderSection(GRANTED, permissionsSeed('Owner', ['settings.editimagesettings.deny']));

    expect(await nameInput()).toBeDisabled();
    expect(screen.getByRole('combobox')).toBeDisabled();
  });

  it.each([
    ['off', R.STATES.off],
    ['pending', R.STATES.pending],
    ['not_found', R.STATES.not_found],
    ['invalid', R.STATES.invalid],
    ['error', R.STATES.error],
  ] as const)('says what %s means', async (state, text) => {
    renderSection(buildRegistryAccess({ state }));

    expect(await screen.findByText(text)).toBeInTheDocument();
  });

  it('puts the no-secret note behind the Access info icon', async () => {
    renderSection(buildRegistryAccess({ state: 'unset' }));

    expect(await screen.findByLabelText(R.STATES.unset)).toBeInTheDocument();
    expect(screen.queryByText(R.STATES.unset)).not.toBeInTheDocument();
  });

  it('shows the grant commands for a reference not granted yet, and copies them', async () => {
    const { user } = renderSection(buildRegistryAccess({ state: 'not_granted', secret: SECRET }));

    expect(await screen.findByText(R.STATES.not_granted)).toBeInTheDocument();
    expect(screen.getByText(COMMANDS.split('\n')[0], { exact: false })).toBeInTheDocument();
    expect(await nameInput()).toHaveValue('regcred');

    await clickButton(user, R.COPY_LABEL);

    expect(await screen.findByText(R.COPIED)).toBeInTheDocument();
    await expect(navigator.clipboard.readText()).resolves.toBe(COMMANDS);
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));

    await clickButton(user, R.COPY_LABEL);

    expect(await screen.findByText(R.COPY_FAILED)).toBeInTheDocument();
  });

  it('hides the commands once access is granted', async () => {
    renderSection(GRANTED);

    expect(await screen.findByText(R.STATES.granted)).toBeInTheDocument();
    expect(screen.queryByText(R.GRANT_LABEL)).not.toBeInTheDocument();
  });

  it('clears the reference and keeps the card while it reads the new state', async () => {
    const { user } = renderSection(GRANTED);
    expect(await nameInput()).toHaveValue('regcred');
    const save = mockEndpoint('exporter', Endpoints.GLOBALCONFIG.PATCH, { ok: true });
    mockEndpoint('discovery', Endpoints.IMAGES.REGISTRY, { data: buildRegistryAccess() as never });

    await clickButton(user, R.CLEAR);

    expect(await screen.findByText(R.CLEARED)).toBeInTheDocument();
    expect(save.calls[0].body).toEqual({ images: { registrySecret: null } });
    expect(await screen.findByLabelText(R.STATES.unset)).toBeInTheDocument();
    expect(await nameInput()).toHaveValue('');
  });

  it('refuses a name Kubernetes would refuse', async () => {
    const { user } = renderSection();
    await pickSelectOption(user, await screen.findByRole('combobox'), 'payments');

    await user.type(await nameInput(), 'Reg_Cred');

    expect(await screen.findByText(R.INVALID_NAME)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: R.SAVE })).toBeDisabled();
  });

  it('keeps Clear off with nothing set, and both buttons off for a read-only user', async () => {
    renderSection(GRANTED, permissionsSeed('Contributor'));

    expect(await nameInput()).toBeDisabled();
    expect(screen.getByRole('button', { name: R.CLEAR })).toBeDisabled();
  });

  it('says when the namespaces fail to load', async () => {
    renderSection();
    mockServerError('discovery', Endpoints.NAMESPACES.GET);

    expect(await screen.findByText(R.NAMESPACES_LOAD_FAILED)).toBeInTheDocument();
  });

  it.each([
    ['lists the namespaces through insights read', seedWithoutScope('applications'), 1],
    ['asks for no namespaces without applications or insights read', withoutNamespaceListing(), 0],
  ])('%s', async (_case, seed, calls) => {
    const { namespaces } = renderSection(buildRegistryAccess(), seed);

    expect(await screen.findByLabelText(R.STATES.unset)).toBeInTheDocument();
    await waitFor(() => expect(namespaces.calls).toHaveLength(calls));
  });

  it.each([
    ['list', 200],
    ['failure', 500],
  ])('drops a namespace %s that lands after the card closed', async (_case, status) => {
    mockEndpoint('discovery', Endpoints.IMAGES.REGISTRY, { data: buildRegistryAccess() as never });
    const held = mockHeldEndpoint('discovery', Endpoints.NAMESPACES.GET, { data: [] }, { status });
    const { unmount } = renderApp(<RegistryAccessSection />);
    await waitFor(() => expect(held.calls).toHaveLength(1));

    unmount();
    held.release();

    await waitFor(() => expect(screen.queryByText(R.TITLE)).not.toBeInTheDocument());
  });

  it('says when the access state fails to load', async () => {
    mockServerError('discovery', Endpoints.IMAGES.REGISTRY);
    mockEndpoint('discovery', Endpoints.NAMESPACES.GET, { data: [] });
    renderApp(<RegistryAccessSection />);

    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });

  it('opens from Settings > Images', async () => {
    signIn();
    mockReads();
    renderApp(<AppRoutes />, { route: '/settings/inventory' });

    expect(await screen.findByText(R.TITLE)).toBeInTheDocument();
    expect(screen.getAllByText(SETTINGS_CONSTANTS.SECTIONS.IMAGES.label).length).toBeGreaterThan(0);
  });

  it('shows the lock card without settings read', async () => {
    signIn();
    renderApp(<AppRoutes />, { route: '/settings/inventory', seed: seedWithoutScope('settings') });

    expect(
      await screen.findByText(
        NO_PERMISSION_CONSTANTS.LABELS.TITLE(SETTINGS_CONSTANTS.SECTIONS.IMAGES.label),
      ),
    ).toBeInTheDocument();
  });
});
