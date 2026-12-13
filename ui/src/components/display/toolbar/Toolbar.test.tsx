import { useState } from 'react';
import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { BUTTON_COLORS } from '../../../constants';
import { clickButton, renderApp } from '../../../test';
import Toolbar from './Toolbar';

// A button that disables itself on click, like Edit while its panel is open.
const SelfDisablingToolbar = () => {
  const [busy, setBusy] = useState(false);
  const edit = { key: 'edit', label: 'Edit', variant: 'ghost' as const, disabled: busy };
  return <Toolbar config={{ buttons: [{ ...edit, onClick: () => setBusy(true) }] }} />;
};

describe('Toolbar buttons', () => {
  it.each([
    ['idle', {}, 1],
    ['with its action in flight', { loading: true }, 0],
  ])('a button %s fires its action %i time(s)', async (_state, flags, calls) => {
    const onClick = vi.fn();
    const buttons = [{ key: 'sync', label: 'Sync', onClick, ...flags }];
    const { user } = renderApp(<Toolbar config={{ buttons }} />);

    await clickButton(user, 'Sync');

    expect(onClick).toHaveBeenCalledTimes(calls);
  });

  it('keeps a button that disables itself on click, without its hover paint', async () => {
    const { user } = renderApp(<SelfDisablingToolbar />);
    const button = screen.getByRole('button', { name: 'Edit' });

    await user.hover(button);
    expect(button.style.backgroundColor).toBe(BUTTON_COLORS.TOOLBAR_HOVER_BG);
    await user.click(button);

    expect(button).toBeDisabled();
    expect(button.style.backgroundColor).not.toBe(BUTTON_COLORS.TOOLBAR_HOVER_BG);
  });
});
