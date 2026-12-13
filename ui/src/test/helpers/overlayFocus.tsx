import { StrictMode, useState, type ReactNode } from 'react';
import { Button, Dropdown, Tooltip } from 'antd';
import { screen, waitFor } from '@testing-library/react';
import { expect, vi, type MockInstance } from 'vitest';
import { KEYBOARD_TOOLTIP_TRIGGER } from '../../constants';
import { clickButton, findDialog } from '../antd';
import { renderApp } from '../render';

const BUTTON = 'Edit';
const MENU_BUTTON = 'More';
const MENU_ITEM = 'Delete';

/** Renders what the trigger opens, given whether it is open and how to close it. */
type Overlay = (open: boolean, onClose: () => void) => ReactNode;

/** A button with a focus tooltip (its handlers call flushSync), or a dropdown menu's item. */
export type OverlayOpener = 'button' | 'menu';

// Edit beside More → Delete. antd keeps a closed menu in the DOM, hidden, with its focused item.
const OverlayHost = ({ overlay }: Readonly<{ overlay: Overlay }>) => {
  const [open, setOpen] = useState(false);
  const openOverlay = () => setOpen(true);
  return (
    <>
      <Tooltip title={BUTTON} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
        <Button onClick={openOverlay}>{BUTTON}</Button>
      </Tooltip>
      <Dropdown
        trigger={['click']}
        menu={{ items: [{ key: MENU_ITEM, label: MENU_ITEM }], onClick: openOverlay }}
      >
        <Button>{MENU_BUTTON}</Button>
      </Dropdown>
      {overlay(open, () => setOpen(false))}
    </>
  );
};

/**
 * Opens the overlay from `opener` under StrictMode, waits for it to take focus, and closes it with
 * `close`. Returns the button focus belongs back on (the menu's for a menu item) and the console
 * errors logged while opening and closing.
 */
export const openAndCloseOverlay = async (
  opener: OverlayOpener,
  overlay: Overlay,
  close: string,
): Promise<{ button: HTMLElement; consoleErrors: MockInstance<typeof console.error> }> => {
  const consoleErrors = vi.spyOn(console, 'error');
  const { user } = renderApp(
    <StrictMode>
      <OverlayHost overlay={overlay} />
    </StrictMode>,
  );
  const name = opener === 'menu' ? MENU_BUTTON : BUTTON;

  await clickButton(user, name);
  if (opener === 'menu') await user.click(await screen.findByRole('menuitem', { name: MENU_ITEM }));
  const dialog = await findDialog();
  await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true));

  await clickButton(user, close);
  return { button: screen.getByRole('button', { name }), consoleErrors };
};
