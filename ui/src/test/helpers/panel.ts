import { screen, waitFor } from '@testing-library/react';
import { expect } from 'vitest';
import { PANEL_SURFACE_CLASS } from '../../constants';

const openPanel = (): HTMLElement => {
  const panel = document.querySelector<HTMLElement>(`.${PANEL_SURFACE_CLASS}`);
  if (!panel) throw new Error('No slide-out panel is open');
  return panel;
};

/** The open slide-out panel, to scope queries (`within`) away from the page behind it. */
export const findPanel = (): Promise<HTMLElement> => waitFor(openPanel);

/** The width a panel is set to, before the screen clamps it (`min(<width>px, …)`). */
export const panelWidth = (panel: HTMLElement): string => {
  const { width } = panel.style;
  return width.slice('min('.length, width.indexOf(','));
};

/** The room a modal leaves on its right for the panel beside it. */
export const modalOffsetRight = (modal: HTMLElement): string | undefined =>
  modal.closest<HTMLElement>('.ant-modal-wrap')?.style.paddingRight;

/** Waits until the slide-out panel has gone, exit animation included. */
export const waitForPanelClose = async (): Promise<void> => {
  await waitFor(() => expect(document.querySelector(`.${PANEL_SURFACE_CLASS}`)).toBeNull());
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
};
