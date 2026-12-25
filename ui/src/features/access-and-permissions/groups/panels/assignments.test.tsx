import type React from 'react';
import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Endpoints } from '../../../../constants';
import { mockEmptyLists, permissionsSeed, renderApp, type StoreSeed } from '../../../../test';
import {
  ROLE_PANEL_CASES,
  describeAssignmentPanel,
  mockOptions,
  renderAssignmentPanel,
} from '../../../../test/contracts/assignmentPanel';
import { buildGroup } from '../../../../test/factories/groups';
import { buildUser } from '../../../../test/factories/users';
import { findPanel } from '../../../../test/helpers/panel';
import type { Role } from '../../roles/models';
import type { User } from '../../users/models';
import { GROUPS_CONSTANTS as GC } from '../constants';
import type { Group } from '../models';
import AttachMemberPanel from './member/AttachMemberPanel';
import AttachRolePanel from './role/AttachRolePanel';

const L = GC.LABELS;

const renderAttachPanel = (
  group: Group,
  field: 'roleRefs' | 'userRefs',
  freshIds: string[] | undefined,
  panel: (onClose: () => void) => React.ReactElement,
  seed: StoreSeed = permissionsSeed(),
) =>
  renderAssignmentPanel(
    { get: Endpoints.GROUPS.GET_BY_ID(group.id), patch: Endpoints.GROUPS.PATCH_BY_ID(group.id) },
    group,
    { field, freshIds },
    panel,
    { ...seed, groups: { groups: [group], loaded: true } },
  );

const renderMemberPanel = (
  group: Group,
  available: User[],
  freshIds?: string[],
  optionsPending?: boolean,
) => {
  mockEmptyLists('exporter', [Endpoints.ROLES.GET_ALL]);
  mockOptions(Endpoints.USERS.GET_ALL, available, optionsPending);
  return renderAttachPanel(group, 'userRefs', freshIds, (onClose) => (
    <AttachMemberPanel open onClose={onClose} group={group} />
  ));
};

describeAssignmentPanel<Role>({
  ...ROLE_PANEL_CASES,
  feature: 'group roles',
  field: 'roleRefs',
  submit: L.PANELS.ATTACH_ROLES.SUBMIT_BUTTON,
  assignedToggle: L.PANELS.ATTACH_ROLES.SHOW_ASSIGNED_BUTTON,
  searchPlaceholder: 'Search roles by name or description...',
  removeLabel: 'Remove role',
  removeDialog: L.ACTIONS.DEASSIGN_ROLE_MODAL_TITLE,
  removeConfirm: L.ACTIONS.DEASSIGN_ROLE_MODAL_CONFIRM,
  saveFailed: L.MESSAGES.UPDATE_FAILED,
  removedToast: (role) => L.MESSAGES.ROLE_DEASSIGNED(role.name),
  render: ({ assigned, available, freshIds, seed, optionsPending }) => {
    const group = buildGroup({ roleRefs: assigned.map((role) => role.id) });
    mockEmptyLists('exporter', [Endpoints.CATEGORIES.GET_BY_SCOPE('roles')]);
    mockOptions(Endpoints.ROLES.GET_ALL, available, optionsPending);
    return renderAttachPanel(
      group,
      'roleRefs',
      freshIds,
      (onClose) => <AttachRolePanel open onClose={onClose} group={group} />,
      seed,
    );
  },
});

describeAssignmentPanel<User>({
  feature: 'group members',
  build: buildUser,
  itemName: (user) => user.username,
  field: 'userRefs',
  submit: L.PANELS.ASSIGN_MEMBERS.SUBMIT_BUTTON,
  assignedToggle: L.PANELS.ASSIGN_MEMBERS.SHOW_ASSIGNED_BUTTON,
  searchPlaceholder: L.PANELS.ASSIGN_MEMBERS.SEARCH_PLACEHOLDER,
  removeLabel: 'Remove member',
  removeDialog: L.ACTIONS.DEASSIGN_MEMBER_MODAL_TITLE,
  removeConfirm: L.ACTIONS.DEASSIGN_MEMBER_MODAL_CONFIRM,
  saveFailed: L.MESSAGES.UPDATE_FAILED,
  removedToast: (user) => L.MESSAGES.MEMBER_DEASSIGNED(user.username),
  loadingOptions: L.MESSAGES.LOADING_MEMBERS,
  render: ({ assigned, available, freshIds, optionsPending }) =>
    renderMemberPanel(
      buildGroup({ userRefs: assigned.map((user) => user.id) }),
      available,
      freshIds,
      optionsPending,
    ),
});

describe('group member panel save', () => {
  /** Ticks `toggled` in the member panel, saves, and gives the body the server received. */
  const toggleAndSave = async (group: Group, available: User[], toggled: User) => {
    const { user, save, onClose } = renderMemberPanel(group, available);
    const panel = within(await findPanel());

    await user.click(
      await panel.findByRole('checkbox', { name: new RegExp(toggled.username, 'i') }),
    );
    await user.click(
      await screen.findByRole('button', {
        name: L.PANELS.ASSIGN_MEMBERS.SUBMIT_BUTTON,
        hidden: true,
      }),
    );

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    return save.calls[0].body;
  };

  it('sends the remaining members when one is unchecked', async () => {
    const [kept, removed] = [buildUser(), buildUser()];
    const group = buildGroup({ userRefs: [kept.id, removed.id] });

    expect(await toggleAndSave(group, [kept, removed], removed)).toEqual({ userRefs: [kept.id] });
  });

  it('adds a member to a group that carries no roles', async () => {
    const added = buildUser();
    const group = buildGroup({ roleRefs: undefined });

    expect(await toggleAndSave(group, [added], added)).toEqual({ userRefs: [added.id] });
  });
});

it('opens no member panel without a group', () => {
  mockEmptyLists('exporter', [Endpoints.ROLES.GET_ALL, Endpoints.USERS.GET_ALL]);

  renderApp(<AttachMemberPanel open onClose={vi.fn()} group={null} />);

  expect(screen.queryByText(L.PANELS.ASSIGN_MEMBERS.TITLE)).not.toBeInTheDocument();
});
