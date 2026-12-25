import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { APP_ROUTES } from '../../../constants';
import { renderApp } from '../../../test';
import { ownerCapabilitiesSeed } from '../../../test/helpers/authApi';
import SettingsMenuItems from './SettingsMenuItems';

const RBAC_ONLY_ENTRIES = ['My Permissions', 'Security', 'Authentication'];

describe('SettingsMenuItems', () => {
  it.each([
    ['lists', true],
    ['hides', false],
  ])('%s the RBAC-only entries when RBAC is %s', (_verb, rbac) => {
    renderApp(<SettingsMenuItems isCollapsed={false} backPath={APP_ROUTES.HOME} />, {
      seed: ownerCapabilitiesSeed(false, rbac),
    });

    expect(screen.getByRole('button', { name: 'Profile' })).toBeInTheDocument();
    RBAC_ONLY_ENTRIES.forEach((name) =>
      expect(screen.queryAllByRole('button', { name })).toHaveLength(rbac ? 1 : 0),
    );
  });
});
