import { screen } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { Endpoints } from '../../../../../constants';
import { clickButton, mockEndpoint, renderApp } from '../../../../../test';
import { PROFILE_SECTION_CONSTANTS } from '../constants';
import AdminPasswordForm from './AdminPasswordForm';

const LABELS = PROFILE_SECTION_CONSTANTS.LABELS.ADMIN_PASSWORD;
const CURRENT = 'current password';
const NEW = 'a brand new password';

const fill = async (user: UserEvent, next = NEW) => {
  await user.type(screen.getByLabelText(LABELS.CURRENT_LABEL), CURRENT);
  await user.type(screen.getByLabelText(LABELS.NEW_LABEL), next);
  await clickButton(user, LABELS.SUBMIT);
};

describe('admin password form', () => {
  it('sends the current and new password, then clears the fields', async () => {
    const change = mockEndpoint<{ currentPassword: string; newPassword: string }>(
      'auth',
      Endpoints.AUTH.ADMIN_PASSWORD,
      {},
    );
    const { user } = renderApp(<AdminPasswordForm />);

    await fill(user);

    expect(await screen.findByText(LABELS.SUCCESS)).toBeInTheDocument();
    expect(change.calls[0].body).toEqual({ currentPassword: CURRENT, newPassword: NEW });
    expect(screen.getByLabelText(LABELS.NEW_LABEL)).toHaveValue('');
  });

  it.each([
    ['short', 'elevenchars'],
    ['over 72 bytes', 'é'.repeat(37)],
  ])('refuses a new password that is %s, inline', async (_case, next) => {
    const change = mockEndpoint('auth', Endpoints.AUTH.ADMIN_PASSWORD, {});
    const { user } = renderApp(<AdminPasswordForm />);

    await fill(user, next);

    expect(await screen.findByText(LABELS.NEW_LENGTH)).toBeInTheDocument();
    expect(change.calls).toHaveLength(0);
  });

  it.each([
    [401, LABELS.CURRENT_WRONG],
    [500, LABELS.ERROR],
  ])('explains a %i', async (status, text) => {
    mockEndpoint('auth', Endpoints.AUTH.ADMIN_PASSWORD, { message: 'refused' }, { status });
    const { user } = renderApp(<AdminPasswordForm />);

    await fill(user);

    expect(await screen.findByText(text)).toBeInTheDocument();
  });
});
