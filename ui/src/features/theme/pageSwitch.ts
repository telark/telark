import { flushSync } from 'react-dom';
import { SIDEBAR_LAYOUT } from '../../constants';

let latestSwitch = 0;

// flushSync, so a second passed-on click sees what the first one changed.
const clickAgain = ({ clientX, clientY }: MouseEvent): void => {
  const click = new MouseEvent('click', { bubbles: true, cancelable: true, clientX, clientY });
  flushSync(() => {
    document.elementFromPoint(clientX, clientY)?.dispatchEvent(click);
  });
};

/**
 * Repaints the page as one cross-fade, or at once with reduced motion or no View Transitions API.
 * `data-theme-switching` turns every element's own transition off meanwhile (index.css): hundreds
 * would start at once, each with its own timing, and restyle the page in every frame.
 */
export const switchPage = (paint: () => void): void => {
  const root = document.documentElement;
  latestSwitch += 1;
  const current = latestSwitch;
  const settle = () => {
    if (current === latestSwitch) delete root.dataset.themeSwitching;
  };
  root.dataset.themeSwitching = '';

  const reduceMotion = globalThis.matchMedia(SIDEBAR_LAYOUT.REDUCED_MOTION_QUERY).matches;
  if (reduceMotion || !('startViewTransition' in document)) {
    paint();
    // The new colors are on screen by the second frame.
    requestAnimationFrame(() => requestAnimationFrame(settle));
    return;
  }
  const transition = document.startViewTransition(() => flushSync(paint));
  // A newer switch skips this fade, which rejects `ready` but still paints.
  transition.ready.catch(() => undefined);
  const settled = transition.finished.then(settle, settle);

  // Chrome gives every click during a fade to the root element, so it ends the fade and goes on
  // to the control under the pointer.
  const onClick = (event: MouseEvent) => {
    if (event.target !== root || current !== latestSwitch) return;
    transition.skipTransition();
    settled.then(() => clickAgain(event));
  };
  document.addEventListener('click', onClick, true);
  settled.then(() => document.removeEventListener('click', onClick, true));
};
