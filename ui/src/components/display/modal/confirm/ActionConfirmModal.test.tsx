import { useState, type ComponentProps } from 'react';
import { Button } from 'antd';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { BUTTON_TEXTS } from '../../../../constants';
import { renderApp, clickButton, findDialog } from '../../../../test';
import { openAndCloseOverlay, type OverlayOpener } from '../../../../test/helpers/overlayFocus';
import { AnimationWrapper } from '../../panels/slide-out';
import ActionConfirmModal from './ActionConfirmModal';

const renderModal = (overrides: Partial<ComponentProps<typeof ActionConfirmModal>> = {}) => {
  const onClose = vi.fn();
  const onConfirm = vi.fn(async () => undefined);
  const view = renderApp(
    <ActionConfirmModal
      open
      onClose={onClose}
      onConfirm={onConfirm}
      title="Delete role"
      action="delete"
      resourceName="release_reviewer"
      {...overrides}
    />,
  );
  return { ...view, onClose, onConfirm };
};

const PANEL_BUTTON = 'Remove';

// Like a manage panel's remove confirm: the modal opens over the panel that holds its trigger.
const PanelConfirmHost = () => {
  const [open, setOpen] = useState(false);
  return (
    <AnimationWrapper open onClose={vi.fn()} title="Manage roles">
      <Button onClick={() => setOpen(true)}>{PANEL_BUTTON}</Button>
      <ActionConfirmModal
        open={open}
        onClose={() => setOpen(false)}
        onConfirm={vi.fn()}
        title="Delete role"
        action="delete"
        resourceName="release_reviewer"
      />
    </AnimationWrapper>
  );
};

const FIELD = 'Search';
const FLASH = 'Flash';

// A confirm whose open is taken back in the same task, before it could show.
const FlashHost = () => {
  const [open, setOpen] = useState(false);
  return (
    <>
      <input aria-label={FIELD} />
      <Button onClick={() => setOpen((was) => !was)}>{FLASH}</Button>
      {open && (
        <ActionConfirmModal
          open
          onClose={vi.fn()}
          onConfirm={vi.fn()}
          title="Delete role"
          action="delete"
          resourceName="release_reviewer"
        />
      )}
    </>
  );
};

describe('action confirmation modal', () => {
  it('asks about the named resource and confirms, then closes', async () => {
    const { user, onConfirm, onClose } = renderModal({
      resourceType: 'role',
      note: 'Members lose access.',
    });

    expect(await findDialog('Delete role')).toHaveTextContent('release_reviewer');
    expect(screen.getByText('Members lose access.')).toBeInTheDocument();
    await clickButton(user, 'delete');

    expect(onConfirm).toHaveBeenCalledOnce();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it('does nothing on cancel but close', async () => {
    const { user, onConfirm, onClose } = renderModal({ confirmText: 'Remove' });

    await clickButton(user, 'Cancel');

    expect(onClose).toHaveBeenCalledOnce();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('shows a custom message instead of the default sentence', async () => {
    renderModal({ customMessage: <em>Custom body</em> });

    expect(await screen.findByText('Custom body')).toBeInTheDocument();
  });

  it('keeps Confirm off when disabled', async () => {
    renderModal({ confirmDisabled: true });

    expect(await screen.findByRole('button', { name: 'delete' })).toBeDisabled();
  });

  it('shows nothing when closed', () => {
    renderModal({ open: false });

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it.each<[string, OverlayOpener]>([
    ['a button', 'button'],
    ['a dropdown menu item, to the menu button', 'menu'],
  ])(
    'opens and gives focus back to what opened it, with no React warning, from %s',
    async (_case, opener) => {
      const { button, consoleErrors } = await openAndCloseOverlay(
        opener,
        (open, onClose) => (
          <ActionConfirmModal
            open={open}
            onClose={onClose}
            onConfirm={vi.fn()}
            title="Delete role"
            action="delete"
            resourceName="release_reviewer"
          />
        ),
        BUTTON_TEXTS.CANCEL,
      );

      await waitFor(() => expect(button).toHaveFocus());
      expect(consoleErrors).not.toHaveBeenCalledWith(expect.stringContaining('flushSync'));
    },
  );

  it('leaves focus alone when it is removed before it could show', async () => {
    const { user } = renderApp(<FlashHost />);
    const field = screen.getByLabelText(FIELD);
    await user.click(field);

    const flash = screen.getByRole('button', { name: FLASH });
    fireEvent.click(flash);
    fireEvent.click(flash);
    await user.keyboard('a');

    expect(field).toHaveFocus();
    expect(field).toHaveValue('a');
  });

  it.each<[string, (user: UserEvent) => Promise<void>]>([
    ['Cancel', (user) => clickButton(user, BUTTON_TEXTS.CANCEL)],
    ['Escape', (user) => user.keyboard('{Escape}')],
  ])('gives focus back into the panel under it, closed with %s', async (_how, close) => {
    const { user } = renderApp(<PanelConfirmHost />);

    const remove = await screen.findByRole('button', { name: PANEL_BUTTON });
    await user.click(remove);
    await findDialog('Delete role');
    await waitFor(() => expect(remove).not.toHaveFocus());
    await close(user);

    await waitFor(() => expect(remove).toHaveFocus());
  });
});
