import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MENU_LABELS, BETA_TAG_TEXT, SIDEBAR_LAYOUT } from '../../../constants';
import { renderApp } from '../../../test';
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
    renderApp(<MenuItems isCollapsed={isCollapsed} />);

    TAGGED_ITEMS.forEach((label) =>
      expect(screen.getByRole('button', { name: name(label) })).toBeInTheDocument(),
    );
    expect(screen.getByRole('button', { name: MENU_LABELS.ROLES })).toBeInTheDocument();
  });

  it('places Images right after Insights in Operations', () => {
    renderApp(<MenuItems isCollapsed />);

    const names = screen.getAllByRole('button').map((button) => button.getAttribute('aria-label'));
    expect(names[names.indexOf(MENU_LABELS.INSIGHTS) + 1]).toBe(MENU_LABELS.IMAGES);
  });
});
