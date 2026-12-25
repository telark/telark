import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MENU_LABELS, BETA_TAG_TEXT, SIDEBAR_LAYOUT } from '../../../constants';
import { renderApp } from '../../../test';
import { ownerCapabilitiesSeed } from '../../../test/helpers/authApi';
import MenuItems from './MenuItems';

const withTag = (label: string) => `${label}, ${BETA_TAG_TEXT}`;
const TAGGED_ITEMS = [MENU_LABELS.IMAGES];

describe('MenuItems', () => {
  it('shows the Beta tag on Inventory only', () => {
    renderApp(<MenuItems />);

    const tags = screen.getAllByText(BETA_TAG_TEXT);
    expect(tags).toHaveLength(TAGGED_ITEMS.length);
    tags.forEach((tag) => expect(tag).toBeVisible());
    TAGGED_ITEMS.forEach((label) => {
      const item = screen.getByRole('button', { name: withTag(label) });
      expect(tags).toContain(within(item).getByText(BETA_TAG_TEXT));
    });
  });

  it('hides the Beta tags on the collapsed rail', () => {
    renderApp(<MenuItems isCollapsed />);

    screen.getAllByText(BETA_TAG_TEXT).forEach((tag) => expect(tag).not.toBeVisible());
  });

  it('leaves the Beta tags off the phone rail', () => {
    const matchMedia = globalThis.matchMedia;
    vi.spyOn(globalThis, 'matchMedia').mockImplementation((query) => ({
      ...matchMedia(query),
      matches: query === SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY,
    }));
    renderApp(<MenuItems isCollapsed />);

    expect(screen.queryByText(BETA_TAG_TEXT)).not.toBeInTheDocument();
    TAGGED_ITEMS.forEach((label) =>
      expect(screen.getByRole('button', { name: label })).toBeInTheDocument(),
    );
  });

  it.each([
    ['expanded, with their tags', false, withTag],
    ['collapsed, without the hidden tags', true, (label: string) => label],
  ])('names the tagged items %s, and no other item', (_state, isCollapsed, name) => {
    renderApp(<MenuItems isCollapsed={isCollapsed} />, {
      seed: ownerCapabilitiesSeed(false),
    });

    TAGGED_ITEMS.forEach((label) =>
      expect(screen.getByRole('button', { name: name(label) })).toBeInTheDocument(),
    );
    expect(screen.getByRole('button', { name: MENU_LABELS.ROLES })).toBeInTheDocument();
  });

  it('lists Protection plans after Applications only when plans are on', () => {
    const { unmount } = renderApp(<MenuItems isCollapsed />);
    expect(
      screen.queryByRole('button', { name: MENU_LABELS.PROTECTION_PLANS }),
    ).not.toBeInTheDocument();
    unmount();

    renderApp(<MenuItems isCollapsed />, {
      seed: ownerCapabilitiesSeed(true),
    });
    const names = screen.getAllByRole('button').map((button) => button.getAttribute('aria-label'));
    expect(names[names.indexOf(MENU_LABELS.APPLICATIONS) + 1]).toBe(MENU_LABELS.PROTECTION_PLANS);
  });

  it('lists Users, Groups and Roles only when RBAC is on', () => {
    const { unmount } = renderApp(<MenuItems isCollapsed />);
    expect(screen.queryByRole('button', { name: MENU_LABELS.USERS })).not.toBeInTheDocument();
    unmount();

    renderApp(<MenuItems isCollapsed />, {
      seed: ownerCapabilitiesSeed(false),
    });
    [MENU_LABELS.USERS, MENU_LABELS.GROUPS, MENU_LABELS.ROLES].forEach((label) =>
      expect(screen.getByRole('button', { name: label })).toBeInTheDocument(),
    );
  });

  it.each([
    ['RBAC and plans', true, true],
    ['RBAC only', false, true],
    ['plans only', true, false],
  ])('lists Categories with %s', (_mode, plans, rbac) => {
    renderApp(<MenuItems isCollapsed />, { seed: ownerCapabilitiesSeed(plans, rbac) });

    expect(screen.getByRole('button', { name: MENU_LABELS.CATEGORIES })).toBeInTheDocument();
  });

  it('hides Categories in single-admin mode without plans', () => {
    renderApp(<MenuItems isCollapsed />, { seed: ownerCapabilitiesSeed(false, false) });

    expect(screen.queryByRole('button', { name: MENU_LABELS.CATEGORIES })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: MENU_LABELS.SETTINGS })).toBeInTheDocument();
  });

  it('places Images right after Insights in Operations', () => {
    renderApp(<MenuItems isCollapsed />);

    const names = screen.getAllByRole('button').map((button) => button.getAttribute('aria-label'));
    expect(names[names.indexOf(MENU_LABELS.INSIGHTS) + 1]).toBe(MENU_LABELS.IMAGES);
  });
});
