import type { ReactElement } from 'react';
import { screen, waitFor, within } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi, type Mock } from 'vitest';
import { NO_PERMISSION_CONSTANTS } from '../../components/shared';
import { BUTTON_TEXTS, EXPORTER_API, FILTER_PANEL, SLIDE_OUT } from '../../constants';
import {
  ATTACHED_ROLES_CONSTANTS as ARC,
  GROUPS_CONSTANTS as GC,
} from '../../features/access-and-permissions/groups/constants';
import { ROLES_CONSTANTS as RC } from '../../features/access-and-permissions/roles/constants';
import type { Role } from '../../features/access-and-permissions/roles/models';
import { ACTION_PERMISSIONS } from '../../features/auth/hooks';
import { CapitalizeFirstLetter } from '../../utils/helpers/format';
import { buildRole } from '../factories/roles';
import {
  mockList,
  mockNetworkError,
  mockPendingEndpoint,
  type EndpointMock,
  type EndpointRef,
} from '../api';
import { server } from '../server';
import { clickAction } from '../helpers/accessForms';
import { findPanel, modalOffsetRight, panelWidth } from '../helpers/panel';
import { renderApp } from '../render';
import { seedWithoutScope, type StoreSeed } from '../store';
import { confirmDialog, findConfirmDialog, mockPermissionsRefresh } from './accessPage';

/** A search no option matches. */
export const NO_MATCH = 'zzqx';

interface PanelSetup<TItem> {
  /** Items already assigned to the record. */
  assigned: TItem[];
  /** Items the panel can assign. */
  available: TItem[];
  /** What the server reports as assigned right now, when another session changed it. */
  freshIds?: string[];
  /** The viewer's permissions, when not an Owner on every scope. */
  seed?: StoreSeed;
  /** Leaves the options unanswered, so the panel stays loading. */
  optionsPending?: boolean;
}

/** Answers the list a panel picks from, or never answers it while `pending`. */
export const mockOptions = (endpoint: EndpointRef, items: readonly unknown[], pending?: boolean) =>
  pending ? mockPendingEndpoint('exporter', endpoint) : mockList('exporter', endpoint, items);

interface PanelHarness {
  user: UserEvent;
  onClose: Mock;
  save: EndpointMock<Record<string, string[]>>;
  /** Makes the next save or removal fail with this message. */
  failSave: () => void;
}

interface AssignedRoutes {
  get: EndpointRef;
  patch: EndpointRef;
}

/** The record as the server keeps it: GET answers its current state, PATCH merges into it. */
const mockAssignedRecord = <TRecord extends object>(
  routes: AssignedRoutes,
  record: TRecord,
  freshIds?: { field: string; ids: string[] },
): Pick<PanelHarness, 'save' | 'failSave'> => {
  let current: object = freshIds ? { ...record, [freshIds.field]: freshIds.ids } : record;
  const save: EndpointMock<Record<string, string[]>> = { calls: [] };
  const url = (route: EndpointRef) => `${EXPORTER_API.BASE_URL}/${route.path}`;
  server.use(
    http.get(url(routes.get), () => HttpResponse.json({ data: current })),
    http.patch(url(routes.patch), async ({ request }) => {
      const body = (await request.json()) as Record<string, string[]>;
      save.calls.push({ body, url: new URL(request.url), headers: request.headers });
      current = { ...current, ...body };
      return HttpResponse.json({ data: current });
    }),
  );
  return {
    save,
    failSave: () => {
      mockNetworkError('exporter', routes.patch);
    },
  };
};

/** Renders a panel whose record saves the way the server does. */
export const renderAssignmentPanel = (
  routes: AssignedRoutes,
  record: object,
  assigned: { field: string; freshIds?: string[] },
  panel: (onClose: () => void) => ReactElement,
  seed?: StoreSeed,
) => {
  mockPermissionsRefresh();
  const fresh = assigned.freshIds && { field: assigned.field, ids: assigned.freshIds };
  const saving = mockAssignedRecord(routes, record, fresh);
  const onClose = vi.fn();
  return { ...renderApp(panel(onClose), { seed }), ...saving, onClose };
};

interface AssignmentPanelContract<TItem extends { id: string }> {
  feature: string;
  build: (overrides?: Partial<TItem>) => TItem;
  /** The name the panel's list shows for an item. */
  itemName: (item: TItem) => string;
  render: (setup: PanelSetup<TItem>) => PanelHarness;
  field: string;
  submit: string;
  assignedToggle: string;
  searchPlaceholder: string;
  removeLabel: string;
  removeDialog: string;
  removeConfirm: string;
  savedToast?: string;
  saveFailed: string;
  removedToast: (item: TItem) => string;
  /** What the list shows while its options load. */
  loadingOptions: string;
  /** A panel with a filter panel: one option, and what makes an item fail it. */
  filter?: { option: string; failing: Partial<TItem> };
  /** The scope a panel's list needs read access to, when it shows its no-access card without it. */
  listScope?: string;
  /** What makes an item grant more than the viewer has, and why its remove button is then off. */
  aboveCaller?: { item: Partial<TItem>; reason: string };
}

/** What the group's and the member's role panels share: one role list, its filter and its gates. */
export const ROLE_PANEL_CASES = {
  build: (overrides?: Partial<Role>) =>
    buildRole({ scopesAndPermissions: [{ scope: 'groups', level: 'ReadOnly' }], ...overrides }),
  itemName: (role: Role) => CapitalizeFirstLetter(role.name),
  loadingOptions: GC.LABELS.MESSAGES.LOADING_ROLES,
  filter: {
    option: GC.LABELS.FILTER.OPTIONS.CUSTOM,
    failing: { type: RC.VALUES.ROLE_TYPE_BUILT_IN },
  },
  listScope: ACTION_PERMISSIONS.roles.view.scope,
  aboveCaller: {
    // The default seed is an Owner on every scope.
    item: { scopesAndPermissions: [{ scope: 'groups', level: 'Admin' }] },
    reason: ARC.TOOLTIPS.EXCEEDS_OWN_ACCESS,
  },
} satisfies Partial<AssignmentPanelContract<Role>>;

/** What every "manage roles / groups / members" panel shares: pick, save, review and remove. */
export const describeAssignmentPanel = <TItem extends { id: string }>(
  contract: AssignmentPanelContract<TItem>,
): void => {
  const named = (item: TItem) => new RegExp(contract.itemName(item), 'i');
  const open = async (setup: PanelSetup<TItem>) => {
    const harness = contract.render(setup);
    const panel = within(await findPanel());
    return { ...harness, panel };
  };
  const openAssignedView = (user: UserEvent) => clickAction(user, contract.assignedToggle);
  const saveButton = () => screen.findByRole('button', { name: contract.submit, hidden: true });

  describe(`${contract.feature} assignment panel`, () => {
    it('lists the options with the assigned ones checked', async () => {
      const [held, free] = [contract.build(), contract.build()];
      const { panel } = await open({ assigned: [held], available: [held, free] });

      expect(await panel.findByRole('checkbox', { name: named(held) })).toBeChecked();
      expect(panel.getByRole('checkbox', { name: named(free) })).not.toBeChecked();
    });

    it('keeps save off until the selection changes', async () => {
      const [held, free] = [contract.build(), contract.build()];
      const { panel, user } = await open({ assigned: [held], available: [held, free] });

      expect(await saveButton()).toBeDisabled();

      await user.click(await panel.findByRole('checkbox', { name: named(free) }));
      expect(await saveButton()).toBeEnabled();

      await user.click(panel.getByRole('checkbox', { name: named(free) }));
      expect(await saveButton()).toBeDisabled();
    });

    it('saves the change on top of what the server holds now', async () => {
      const [held, free, addedElsewhere] = [contract.build(), contract.build(), contract.build()];
      const { panel, user, save, onClose } = await open({
        assigned: [held],
        available: [held, free, addedElsewhere],
        freshIds: [held.id, addedElsewhere.id],
      });

      await user.click(await panel.findByRole('checkbox', { name: named(free) }));
      await user.click(await saveButton());

      await waitFor(() => expect(onClose).toHaveBeenCalled());
      expect(save.calls[0].body).toEqual({
        [contract.field]: [held.id, addedElsewhere.id, free.id],
      });
      if (contract.savedToast) {
        expect(await screen.findByText(contract.savedToast)).toBeInTheDocument();
      }
    });

    it('stays open and reports a failed save', async () => {
      const free = contract.build();
      const { panel, user, failSave, onClose } = await open({ assigned: [], available: [free] });
      failSave();

      await user.click(await panel.findByRole('checkbox', { name: named(free) }));
      await user.click(await saveButton());

      expect(await screen.findByText(contract.saveFailed)).toBeInTheDocument();
      expect(onClose).not.toHaveBeenCalled();
    });

    it('narrows the list by search', async () => {
      const [kept, dropped] = [contract.build(), contract.build()];
      const { panel, user } = await open({ assigned: [], available: [kept, dropped] });
      await panel.findByRole('checkbox', { name: named(kept) });

      await user.type(
        panel.getByPlaceholderText(contract.searchPlaceholder),
        contract.itemName(kept),
      );

      await waitFor(() =>
        expect(panel.queryByRole('checkbox', { name: named(dropped) })).not.toBeInTheDocument(),
      );
    });

    it('keeps save off while the options load', async () => {
      const held = contract.build();
      const { panel } = await open({ assigned: [held], available: [held], optionsPending: true });

      expect(await panel.findByText(contract.loadingOptions)).toBeVisible();
      expect(await saveButton()).toBeDisabled();
    });

    it('keeps the whole selection when a search hides every option', async () => {
      const [held, free] = [contract.build(), contract.build()];
      const { panel, user, save } = await open({ assigned: [held], available: [held, free] });
      await panel.findByRole('checkbox', { name: named(held) });
      const search = panel.getByPlaceholderText(contract.searchPlaceholder);
      const hideAll = async () => {
        await user.type(search, NO_MATCH);
        await waitFor(() => expect(panel.queryAllByRole('checkbox')).toHaveLength(0));
      };

      await hideAll();
      expect(await saveButton()).toBeDisabled();

      await user.clear(search);
      await user.click(await panel.findByRole('checkbox', { name: named(free) }));
      await hideAll();
      await user.click(await saveButton());

      await waitFor(() => expect(save.calls).toHaveLength(1));
      expect(save.calls[0].body).toEqual({ [contract.field]: [held.id, free.id] });
    });

    it('never saves from the search box', async () => {
      const held = contract.build();
      const { panel, user, save, onClose } = await open({ assigned: [held], available: [held] });
      await panel.findByRole('checkbox', { name: named(held) });

      await user.type(panel.getByPlaceholderText(contract.searchPlaceholder), `${NO_MATCH}{Enter}`);
      await openAssignedView(user);
      await user.type(panel.getByPlaceholderText(contract.searchPlaceholder), '{Enter}');

      expect(save.calls).toHaveLength(0);
      expect(onClose).not.toHaveBeenCalled();
    });

    it('removes an assigned item from the assigned view', async () => {
      const [held, other] = [contract.build(), contract.build()];
      const { panel, user, save } = await open({
        assigned: [held, other],
        available: [held, other],
      });
      await panel.findByRole('checkbox', { name: named(held) });

      await openAssignedView(user);
      const removeButtons = await panel.findAllByRole('button', { name: contract.removeLabel });
      await user.click(removeButtons[0]);
      await confirmDialog(user, contract.removeDialog, contract.removeConfirm);

      expect(await screen.findByText(contract.removedToast(held))).toBeInTheDocument();
      expect(save.calls[0].body).toEqual({ [contract.field]: [other.id] });
      await waitFor(() =>
        expect(panel.getAllByRole('button', { name: contract.removeLabel })).toHaveLength(1),
      );
    });

    it('keeps the remove confirm clear of the expanded panel', async () => {
      const held = contract.build();
      const { panel, user } = await open({ assigned: [held], available: [held] });
      await panel.findByRole('checkbox', { name: named(held) });

      await user.click(panel.getByRole('button', { name: SLIDE_OUT.EXPAND_TOOLTIP }));
      await openAssignedView(user);
      await user.click(await panel.findByRole('button', { name: contract.removeLabel }));
      const confirm = await findConfirmDialog(contract.removeDialog);

      expect(modalOffsetRight(confirm)).toBe(panelWidth(await findPanel()));
    });

    it('keeps the item when the removal fails', async () => {
      const held = contract.build();
      const { panel, user, failSave } = await open({ assigned: [held], available: [held] });
      await panel.findByRole('checkbox', { name: named(held) });
      failSave();

      await openAssignedView(user);
      await user.click(await panel.findByRole('button', { name: contract.removeLabel }));
      await confirmDialog(user, contract.removeDialog, contract.removeConfirm);

      await waitFor(() =>
        expect(panel.getByRole('button', { name: contract.removeLabel })).toBeInTheDocument(),
      );
    });

    const { filter } = contract;
    if (filter) {
      it('narrows the list by a filter, which reset undoes and apply keeps', async () => {
        const [kept, dropped] = [contract.build(), contract.build(filter.failing)];
        const { panel, user } = await open({ assigned: [], available: [kept, dropped] });
        const droppedBox = () => panel.queryByRole('checkbox', { name: named(dropped) });
        await panel.findByRole('checkbox', { name: named(dropped) });

        await clickAction(user, FILTER_PANEL.TITLE);
        const filters = within(await screen.findByRole('dialog', { name: FILTER_PANEL.TITLE }));
        await user.click(filters.getByRole('button', { name: filter.option }));
        await waitFor(() => expect(droppedBox()).not.toBeInTheDocument());
        await user.click(filters.getByRole('button', { name: BUTTON_TEXTS.RESET }));
        await waitFor(() => expect(droppedBox()).toBeInTheDocument());

        await user.click(filters.getByRole('button', { name: filter.option }));
        await user.click(filters.getByRole('button', { name: BUTTON_TEXTS.APPLY }));

        // The filter button is off while the filter panel is open.
        await waitFor(() =>
          expect(panel.getByRole('button', { name: new RegExp(FILTER_PANEL.TITLE) })).toBeEnabled(),
        );
        expect(droppedBox()).not.toBeInTheDocument();
        expect(panel.getByRole('checkbox', { name: named(kept) })).toBeInTheDocument();
      });
    }

    const { listScope } = contract;
    if (listScope) {
      it('shows no search row and no save without read access to the list', async () => {
        const { panel } = await open({
          assigned: [],
          available: [contract.build()],
          seed: seedWithoutScope(listScope),
        });

        expect(await panel.findByText(NO_PERMISSION_CONSTANTS.LABELS.EMPTY_TITLE)).toBeVisible();
        expect(panel.queryByPlaceholderText(contract.searchPlaceholder)).not.toBeInTheDocument();
        const filterButton = { name: new RegExp(FILTER_PANEL.TITLE) };
        expect(panel.queryByRole('button', filterButton)).not.toBeInTheDocument();
        expect(await saveButton()).toBeDisabled();
      });
    }

    const { aboveCaller } = contract;
    if (aboveCaller) {
      it('keeps remove off for an item that grants more than the viewer has', async () => {
        const held = contract.build(aboveCaller.item);
        const { panel, user } = await open({ assigned: [held], available: [held] });

        await openAssignedView(user);
        const remove = await panel.findByRole('button', { name: contract.removeLabel });
        expect(remove).toBeDisabled();
        await user.hover(remove);
        // The view toggle's own tooltip can still be open from the click.
        const why = await screen.findByRole('tooltip', { name: aboveCaller.reason });
        expect(why).toBeInTheDocument();
      });
    }
  });
};
