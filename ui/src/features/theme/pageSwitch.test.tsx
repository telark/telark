import { fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ThemeToggleButton from '../../components/layout/header/ThemeToggleButton';
import { Endpoints, HEADER_LAYOUT, SIDEBAR_LAYOUT, type PageTheme } from '../../constants';
import { mockEndpoint, permissionsSeed, renderApp } from '../../test';
import { signIn } from '../../test/helpers/session';
import { useAppliedTheme } from './hooks';

const { THEME_TOGGLE_LABELS: LABELS } = HEADER_LAYOUT;
const root = document.documentElement;

// The app root's hook, as in App.tsx.
const AppliedTheme = () => {
  useAppliedTheme();
  return null;
};

const setup = () => {
  const account = signIn({ settings: { theme: 'dark' } });
  const answer = { data: account } as never;
  mockEndpoint('exporter', Endpoints.USERS.GET_BY_ID(account.id), answer);
  mockEndpoint('exporter', Endpoints.USERS.PATCH_BY_ID(account.id), answer);
  return renderApp(
    <>
      <AppliedTheme />
      <ThemeToggleButton />
    </>,
    { seed: { ...permissionsSeed(), theme: { preference: 'dark' } } },
  );
};

const getSwitch = (next: PageTheme) => screen.getByRole('button', { name: LABELS[next] });

// jsdom has no View Transitions API. Each fade waits for paint() and end(), as a browser's
// waits for its frames, and a skipped one ends by itself once painted.
const installFades = () => {
  const fades: { paint: () => void; end: () => void }[] = [];
  const start = vi.fn((update: () => void) => {
    const { promise: finished, resolve: end } = Promise.withResolvers<void>();
    const paint = vi.fn(update);
    fades.push({ paint, end });
    const skipTransition = () => {
      if (paint.mock.calls.length === 0) paint();
      end();
    };
    return { ready: Promise.reject(new Error('skipped')), finished, skipTransition };
  });
  Object.defineProperty(document, 'startViewTransition', { configurable: true, value: start });
  return fades;
};

describe('page theme switch', () => {
  beforeEach(() => {
    delete root.dataset.themeSwitching;
  });

  afterEach(() => {
    Reflect.deleteProperty(document, 'startViewTransition');
    Reflect.deleteProperty(document, 'elementFromPoint');
    vi.restoreAllMocks();
  });

  it('changes the whole page inside one fade, with no transition of its own', async () => {
    const fades = installFades();
    const { user } = setup();

    await user.click(getSwitch('light'));

    expect(fades).toHaveLength(1);
    expect(root).toHaveAttribute('data-theme', 'dark');
    expect(getSwitch('light')).toBeInTheDocument();
    expect(root).toHaveAttribute('data-theme-switching');

    fades[0]?.paint();

    expect(root).toHaveAttribute('data-theme', 'light');
    expect(await screen.findByRole('button', { name: LABELS.dark })).toBeInTheDocument();

    fades[0]?.end();

    await waitFor(() => expect(root).not.toHaveAttribute('data-theme-switching'));
  });

  it('ends on the last choice when a second click comes before the first paint', async () => {
    const fades = installFades();
    const { user } = setup();

    await user.click(getSwitch('light'));
    await user.click(getSwitch('light'));
    fades.forEach(({ paint }) => paint());

    expect(fades).toHaveLength(2);
    expect(root).toHaveAttribute('data-theme', 'dark');

    // The older fade ending leaves the newer one covered.
    fades[0]?.end();
    await Promise.resolve();
    expect(root).toHaveAttribute('data-theme-switching');
  });

  it('passes on a click the browser gave to the root element during the fade', async () => {
    const fades = installFades();
    const { user } = setup();
    const button = getSwitch('light');
    document.elementFromPoint = () => button;
    await user.click(button);
    fades[0]?.paint();

    fireEvent.click(root);
    await waitFor(() => expect(fades).toHaveLength(2));
    fades[1]?.paint();

    expect(root).toHaveAttribute('data-theme', 'dark');
  });

  it('switches at once with reduced motion', async () => {
    const fades = installFades();
    const { matchMedia } = globalThis;
    vi.spyOn(globalThis, 'matchMedia').mockImplementation((query) => ({
      ...matchMedia(query),
      matches: query === SIDEBAR_LAYOUT.REDUCED_MOTION_QUERY,
    }));
    const { user } = setup();

    await user.click(getSwitch('light'));

    expect(fades).toHaveLength(0);
    expect(root).toHaveAttribute('data-theme', 'light');
  });

  it('switches at once in a browser without view transitions', async () => {
    const { user } = setup();

    await user.click(getSwitch('light'));

    expect(root).toHaveAttribute('data-theme', 'light');
    await waitFor(() => expect(root).not.toHaveAttribute('data-theme-switching'));
  });
});
