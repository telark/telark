import { StrictMode, useState } from 'react';
import { Button, Tooltip } from 'antd';
import { screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { BUTTON_TEXTS, KEYBOARD_TOOLTIP_TRIGGER } from '../../../../constants';
import { ROLES_CONSTANTS as RC } from '../../../../features/access-and-permissions/roles/constants';
import { clickButton, renderApp } from '../../../../test';
import { findRow } from '../../../../test/contracts/accessPage';
import { buildRole } from '../../../../test/factories/roles';
import { renderRoles } from '../../../../test/helpers/accessPages';
import { openAndCloseOverlay } from '../../../../test/helpers/overlayFocus';
import AnimationWrapper from './AnimationWrapper';

const TRIGGER = 'Protect app';
const TITLE = 'Create Protection Plan';

// A trigger like Protect app: an antd Tooltip that opens on focus, whose handlers call flushSync.
// `perOpen` mounts the panel with each open, like Edit plan, so StrictMode runs its effects twice.
const TooltipTriggerHost = ({ perOpen }: Readonly<{ perOpen: boolean }>) => {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Tooltip title={TRIGGER} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
        <Button onClick={() => setOpen(true)}>{TRIGGER}</Button>
      </Tooltip>
      {(open || !perOpen) && (
        <AnimationWrapper open={open} onClose={() => setOpen(false)} title={TITLE}>
          {TITLE}
        </AnimationWrapper>
      )}
    </>
  );
};

describe('slide-out panel frame', () => {
  it('opens as a modal dialog named by its title', async () => {
    const { user } = renderRoles([buildRole({ name: 'release_team' })]);
    await user.click(await findRow('release_team'));

    expect(
      await screen.findByRole('dialog', { name: RC.LABELS.PANELS.VIEW.TITLE }),
    ).toHaveAttribute('aria-modal', 'true');
  });

  it('is an open native dialog that undoes the browser dialog box', async () => {
    const { user } = renderRoles([buildRole({ name: 'release_team' })]);
    await user.click(await findRow('release_team'));

    const frame = await screen.findByRole('dialog', { name: RC.LABELS.PANELS.VIEW.TITLE });

    expect(frame.tagName).toBe('DIALOG');
    expect(frame).toHaveAttribute('open');
    const { left, height, margin, padding, borderTopStyle, borderLeftStyle, color } = frame.style;
    expect({ left, height, margin, padding, borderTopStyle, borderLeftStyle, color }).toEqual({
      left: 'auto',
      height: 'auto',
      margin: '0px',
      padding: '0px',
      borderTopStyle: 'none',
      borderLeftStyle: 'none',
      color: 'inherit',
    });
  });
});

describe('slide-out panel focus', () => {
  it.each([
    ['stays mounted', false],
    ['mounts with each open, under StrictMode', true],
  ])(
    'takes focus and gives it back to a tooltip trigger, with no React warning, when the panel %s',
    async (_case, perOpen) => {
      const error = vi.spyOn(console, 'error');
      const host = <TooltipTriggerHost perOpen={perOpen} />;
      const { user } = renderApp(perOpen ? <StrictMode>{host}</StrictMode> : host);

      await clickButton(user, TRIGGER);
      const panel = await screen.findByRole('dialog', { name: TITLE });
      await waitFor(() => expect(panel).toHaveFocus());

      await clickButton(user, BUTTON_TEXTS.CLOSE);
      await waitFor(() => expect(screen.getByRole('button', { name: TRIGGER })).toHaveFocus());
      expect(error).not.toHaveBeenCalledWith(expect.stringContaining('flushSync'));
    },
  );

  it('gives focus back to the menu button when a dropdown menu item opened the panel', async () => {
    const { button } = await openAndCloseOverlay(
      'menu',
      (open, onClose) => (
        <AnimationWrapper open={open} onClose={onClose} title={TITLE}>
          {TITLE}
        </AnimationWrapper>
      ),
      BUTTON_TEXTS.CLOSE,
    );

    await waitFor(() => expect(button).toHaveFocus());
  });
});
