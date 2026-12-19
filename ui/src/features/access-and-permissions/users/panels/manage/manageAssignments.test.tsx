import type React from 'react';
import { screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { Endpoints, SLIDE_OUT } from '../../../../../constants';
import {
  clickAction,
  mockEmptyLists,
  mockList,
  renderApp,
  type EndpointRef,
  type StoreSeed,
} from '../../../../../test';
import {
  ROLE_PANEL_CASES,
  describeAssignmentPanel,
  mockOptions,
  renderAssignmentPanel,
} from '../../../../../test/contracts/assignmentPanel';
import { buildGroup } from '../../../../../test/factories/groups';
import { buildRole } from '../../../../../test/factories/roles';
import { buildUser } from '../../../../../test/factories/users';
import { CapitalizeFirstLetter } from '../../../../../utils/helpers/format';
import type { Group } from '../../../groups/models';
import { ATTACHED_ROLES_CONSTANTS as ARC } from '../../../groups/constants';
import { findPanel } from '../../../../../test/helpers/panel';
import type { Role } from '../../../roles/models';
import { USERS_CONSTANTS as UC } from '../../constants';
import type { User } from '../../models';
import ManageUserGroupPanel from './group/ManageUserGroupPanel';
import ManageUserRolePanel from './role/ManageUserRolePanel';

const L = UC.LABELS;

const renderManagePanel = (
  holder: User,
  field: 'roleRefs' | 'groupRefs',
  freshIds: string[] | undefined,
  panel: (onClose: () => void) => React.ReactElement,
  seed?: StoreSeed,
) =>
  renderAssignmentPanel(
    { get: Endpoints.USERS.GET_BY_ID(holder.id), patch: Endpoints.USERS.PATCH_BY_ID(holder.id) },
    holder,
    { field, freshIds },
    panel,
    seed,
  );

describeAssignmentPanel<Role>({
  ...ROLE_PANEL_CASES,
  feature: 'user roles',
  field: 'roleRefs',
  submit: L.PANELS.MANAGE_ROLE.SUBMIT_BUTTON,
  assignedToggle: L.PANELS.MANAGE_ROLE.SHOW_ASSIGNED_BUTTON,
  searchPlaceholder: L.PANELS.MANAGE_ROLE.SEARCH_PLACEHOLDER,
  removeLabel: 'Remove role',
  removeDialog: L.ACTIONS.DEASSIGN_ROLE_MODAL_TITLE,
  removeConfirm: L.ACTIONS.DEASSIGN_ROLE_MODAL_CONFIRM,
  savedToast: L.MESSAGES.ROLE_ASSIGNED('Sre Oncall'),
  saveFailed: L.MESSAGES.ROLE_ASSIGN_FAILED,
  removedToast: (role) => L.MESSAGES.ROLE_DEASSIGNED(role.name),
  render: ({ assigned, available, freshIds, seed, optionsPending }) => {
    const holder = buildUser({ roleRefs: assigned.map((role) => role.id), fullname: 'Sre Oncall' });
    mockEmptyLists('exporter', [
      Endpoints.GROUPS.GET_ALL,
      Endpoints.CATEGORIES.GET_BY_SCOPE('roles'),
    ]);
    mockOptions(Endpoints.ROLES.GET_ALL, available, optionsPending);
    return renderManagePanel(
      holder,
      'roleRefs',
      freshIds,
      (onClose) => <ManageUserRolePanel open onClose={onClose} user={holder} />,
      seed,
    );
  },
});

describeAssignmentPanel<Group>({
  feature: 'user groups',
  build: buildGroup,
  itemName: (group) => CapitalizeFirstLetter(group.name),
  field: 'groupRefs',
  submit: L.PANELS.MANAGE_GROUP.SUBMIT_BUTTON,
  assignedToggle: L.PANELS.MANAGE_GROUP.SHOW_ASSIGNED_BUTTON,
  searchPlaceholder: L.PANELS.MANAGE_GROUP.SEARCH_PLACEHOLDER,
  removeLabel: 'Remove group',
  removeDialog: L.ACTIONS.DEASSIGN_GROUP_MODAL_TITLE,
  removeConfirm: L.ACTIONS.DEASSIGN_GROUP_MODAL_CONFIRM,
  savedToast: L.MESSAGES.GROUP_ASSIGNED('Sre Oncall'),
  saveFailed: L.MESSAGES.GROUP_ASSIGN_FAILED,
  removedToast: (group) => L.MESSAGES.GROUP_DEASSIGNED(group.name),
  loadingOptions: L.MESSAGES.LOADING_GROUPS,
  render: ({ assigned, available, freshIds, optionsPending }) => {
    const holder = buildUser({
      groupRefs: assigned.map((group) => group.id),
      fullname: 'Sre Oncall',
    });
    mockEmptyLists('exporter', [Endpoints.ROLES.GET_ALL]);
    mockOptions(Endpoints.GROUPS.GET_ALL, available, optionsPending);
    return renderManagePanel(holder, 'groupRefs', freshIds, (onClose) => (
      <ManageUserGroupPanel open onClose={onClose} user={holder} />
    ));
  },
});

it('opens no group panel without a user', () => {
  mockEmptyLists('exporter', [Endpoints.ROLES.GET_ALL, Endpoints.GROUPS.GET_ALL]);

  renderApp(<ManageUserGroupPanel open onClose={vi.fn()} user={null} />);

  expect(screen.queryByText(L.PANELS.MANAGE_GROUP.TITLE)).not.toBeInTheDocument();
});

it.each<[string, string, EndpointRef[], (holder: User, onClose: () => void) => React.ReactElement]>(
  [
    [
      'role',
      L.PANELS.MANAGE_ROLE.TITLE,
      [
        Endpoints.GROUPS.GET_ALL,
        Endpoints.ROLES.GET_ALL,
        Endpoints.CATEGORIES.GET_BY_SCOPE('roles'),
      ],
      (holder, onClose) => <ManageUserRolePanel open onClose={onClose} user={holder} />,
    ],
    [
      'group',
      L.PANELS.MANAGE_GROUP.TITLE,
      [Endpoints.ROLES.GET_ALL, Endpoints.GROUPS.GET_ALL],
      (holder, onClose) => <ManageUserGroupPanel open onClose={onClose} user={holder} />,
    ],
  ],
)(
  'names the %s panel by username when the member has no full name',
  async (_, title, reads, panel) => {
    const holder = buildUser({ fullname: '' });
    mockEmptyLists('exporter', reads);
    renderManagePanel(holder, 'roleRefs', undefined, (onClose) => panel(holder, onClose));

    expect(
      await within(await findPanel()).findByText(
        SLIDE_OUT.ENTITY_TITLE(title, CapitalizeFirstLetter(holder.username)),
      ),
    ).toBeInTheDocument();
  },
);

it('keeps a role the user gets through a group out of the picker and lists it under From groups', async () => {
  const role = buildRole({ scopesAndPermissions: [{ scope: 'groups', level: 'ReadOnly' }] });
  const team = buildGroup({ roleRefs: [role.id] });
  const holder = buildUser({ groupRefs: [team.id] });
  mockEmptyLists('exporter', [Endpoints.CATEGORIES.GET_BY_SCOPE('roles')]);
  mockList('exporter', Endpoints.GROUPS.GET_ALL, [team]);
  mockList('exporter', Endpoints.ROLES.GET_ALL, [role]);
  const { user } = renderManagePanel(holder, 'roleRefs', undefined, (onClose) => (
    <ManageUserRolePanel open onClose={onClose} user={holder} />
  ));
  const panel = within(await findPanel());
  const inherited = L.MESSAGES.ROLE_INHERITED_FROM_GROUP(CapitalizeFirstLetter(team.name));

  expect(await panel.findByText(inherited)).toBeInTheDocument();
  await clickAction(user, L.PANELS.MANAGE_ROLE.FROM_GROUPS_BUTTON);

  expect(await panel.findByText(ARC.LABELS.FROM_GROUPS(team.name))).toBeInTheDocument();
  expect(panel.queryByText(inherited)).not.toBeInTheDocument();
});
