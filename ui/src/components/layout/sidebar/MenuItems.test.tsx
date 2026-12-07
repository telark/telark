import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MENU_LABELS, NEW_TAG_TEXT, SIDEBAR_LAYOUT } from '../../../constants';
import { renderApp } from '../../../test';
import MenuItems from './MenuItems';

const withNewTag = (label: string) => `${label}, ${NEW_TAG_TEXT}`;
const NEW_ITEMS = [MENU_LABELS.CATEGORIES, MENU_LABELS.IMAGES];

describe('MenuItems', () => {
  it('shows the New tag on Categories and Images only', () => {
    renderApp(<MenuItems />);

    const tags = screen.getAllByText(NEW_TAG_TEXT);
    expect(tags).toHaveLength(NEW_ITEMS.length);
    tags.forEach((tag) => expect(tag).toBeVisible());
    NEW_ITEMS.forEach((label) => {
      const item = screen.getByRole('button', { name: withNewTag(label) });
      expect(tags).toContain(within(item).getByText(NEW_TAG_TEXT));
    });
  });

  it('hides the New tags on the collapsed rail', () => {
    renderApp(<MenuItems isCollapsed />);

    screen.getAllByText(NEW_TAG_TEXT).forEach((tag) => expect(tag).not.toBeVisible());
  });

  it('leaves the New tags off the phone rail', () => {
    const matchMedia = globalThis.matchMedia;
    vi.spyOn(globalThis, 'matchMedia').mockImplementation((query) => ({
      ...matchMedia(query),
      matches: query === SIDEBAR_LAYOUT.FORCE_COLLAPSE_QUERY,
    }));
    renderApp(<MenuItems isCollapsed />);

    expect(screen.queryByText(NEW_TAG_TEXT)).not.toBeInTheDocument();
    NEW_ITEMS.forEach((label) =>
      expect(screen.getByRole('button', { name: label })).toBeInTheDocument(),
    );
  });

  it.each([
    ['expanded, with their tags', false, withNewTag],
    ['collapsed, without the hidden tags', true, (label: string) => label],
  ])('names the new items %s, and no other item', (_state, isCollapsed, name) => {
    renderApp(<MenuItems isCollapsed={isCollapsed} />);

    NEW_ITEMS.forEach((label) =>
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
