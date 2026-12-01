import { waitFor, screen, within } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { BUTTON_TEXTS, Endpoints, FILTER_PANEL, LIST_TOOLBAR } from '../../../../constants';
import { clickButton, mockEmptyLists } from '../../../../test';
import { findRow } from '../../../../test/contracts/accessPage';
import { buildGroup } from '../../../../test/factories/groups';
import { buildRole } from '../../../../test/factories/roles';
import { clickAction, pressIn } from '../../../../test/helpers/accessForms';
import {
  GROUP_CATEGORY,
  ROLE_CATEGORY,
  renderGroups,
  renderRoles,
} from '../../../../test/helpers/accessPages';
import { filterChipLabels } from '../../../../test/helpers/filterPanel';
import { findPanel } from '../../../../test/helpers/panel';
import { CATEGORIES_CONSTANTS as CC } from '../../categories/constants';
import { GROUPS_CONSTANTS as GC } from '../../groups/constants';
import type { RoleStatus } from '../../roles/models';

// A role's status is stored as the filter option shows it.
const INACTIVE: RoleStatus = 'Inactive';

/** Renders a list page with two records, the first one the filter keeps. */
const listOf =
  <T extends { name: string }>(render: (items: T[]) => { user: UserEvent }, items: T[]) =>
  () => ({ ...render(items), names: items.map((item) => item.name) });

const filterBy = async (user: UserEvent, option: string, dropped: string) => {
  await clickAction(user, FILTER_PANEL.TITLE);
  const panel = await findPanel();
  await user.click(await within(panel).findByText(option));
  await pressIn(user, panel, BUTTON_TEXTS.APPLY);
  await waitFor(() => expect(screen.queryByText(dropped)).not.toBeInTheDocument());
};

describe('list filter chips', () => {
  it.each([
    [
      'roles by category',
      listOf(renderRoles, [buildRole({ categoryRef: ROLE_CATEGORY.id }), buildRole()]),
      ROLE_CATEGORY.name,
      ROLE_CATEGORY.name,
    ],
    [
      'roles by status',
      listOf(renderRoles, [buildRole({ status: INACTIVE }), buildRole()]),
      GC.LABELS.FILTER.OPTIONS.INACTIVE,
      INACTIVE,
    ],
    [
      'groups by category',
      listOf(renderGroups, [buildGroup({ categoryRef: GROUP_CATEGORY.id }), buildGroup()]),
      GROUP_CATEGORY.name,
      GROUP_CATEGORY.name,
    ],
  ])('filters %s, names the chip, and its X clears it', async (_, render, option, chip) => {
    const {
      user,
      names: [kept, dropped],
    } = render();
    await findRow(kept);

    await filterBy(user, option, dropped);

    expect(filterChipLabels()).toEqual([chip]);
    await clickButton(user, LIST_TOOLBAR.REMOVE_CHIP_LABEL);
    expect(await findRow(dropped)).toBeInTheDocument();
  });

  it('names a filtered group category by its id once another session deletes it', async () => {
    const [kept, dropped] = [buildGroup({ categoryRef: GROUP_CATEGORY.id }), buildGroup()];
    const { user } = renderGroups([kept, dropped]);
    await findRow(kept.name);
    await filterBy(user, GROUP_CATEGORY.name, dropped.name);

    // A panel's mount reloads the categories, which no longer hold the filtered one.
    mockEmptyLists('exporter', [Endpoints.CATEGORIES.GET_BY_SCOPE(CC.SCOPES.GROUPS)]);
    await clickAction(user, GC.LABELS.FORM.BUTTON_TEXT);
    await pressIn(user, await findPanel(), BUTTON_TEXTS.CANCEL);

    await waitFor(() => expect(filterChipLabels()).toEqual([GROUP_CATEGORY.id]));
  });
});
