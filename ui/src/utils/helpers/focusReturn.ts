const inMenu = (target: EventTarget | null): boolean =>
  target instanceof Element && target.closest('[role="menu"]') !== null;

// antd keeps a closed dropdown's menu in the DOM, hidden and linked to nothing, so a panel or modal
// opened from a menu item gives focus back to what focus entered that menu from: its button.
let menuOpener: EventTarget | null = null;
document.addEventListener('focusin', ({ target, relatedTarget }) => {
  if (inMenu(target) && !inMenu(relatedTarget)) menuOpener = relatedTarget;
});

/** What a panel or modal opening now gives focus back to when it closes. */
export const focusReturnTarget = (): EventTarget | null => {
  const active = document.activeElement;
  return inMenu(active) ? menuOpener : active;
};
