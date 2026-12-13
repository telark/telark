import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { APP_ROUTES, DEFAULT_COLORS } from '../../../../constants';
import { currentLocation, renderApp } from '../../../../test';
import DashboardRow from './DashboardRow';

const TITLE = 'freeze-failed';

describe('dashboard row', () => {
  it.each(['{Enter}', ' '])('opens its link with %j', async (key) => {
    const { user } = renderApp(
      <DashboardRow
        dotColor={DEFAULT_COLORS.DANGER}
        title={TITLE}
        to={APP_ROUTES.PROTECTION_PLANS}
      />,
    );

    screen.getByRole('button', { name: TITLE }).focus();
    await user.keyboard(key);

    expect(currentLocation()).toBe(APP_ROUTES.PROTECTION_PLANS);
  });

  it('offers no button without a link', () => {
    renderApp(<DashboardRow dotColor={DEFAULT_COLORS.DANGER} title={TITLE} />);

    expect(screen.getByText(TITLE)).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });
});
