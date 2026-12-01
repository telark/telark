import React, { useCallback, useMemo } from 'react';
import { Checkbox, Form } from 'antd';
import { SelectableListItem } from '../../../../../../../components/display/list';
import { USERS_CONSTANTS as UC } from '../../../../constants';
import {
  ATTACHED_MEMBERS_CONSTANTS as AMC,
  ATTACHED_ROLES_CONSTANTS as ARC,
} from '../../../../../groups/constants';
import { CapitalizeFirstLetter, SentenceCase } from '../../../../../../../utils/helpers/format';
import type { Group } from '../../../../../groups/models';
import { SPACING } from '../../../../../../../constants';

interface UserGroupSelectListProps {
  groups?: Group[];
  loading: boolean;
  allGroups?: Group[];
  blockedReason?: (groupId: string) => string | undefined;
}

const UserGroupSelectList: React.FC<UserGroupSelectListProps> = ({
  groups,
  loading,
  allGroups,
  blockedReason,
}) => {
  const form = Form.useFormInstance();
  const watchedSelectedGroups = Form.useWatch('groupRefs', form);
  const currentSelectedGroups = useMemo(
    () => (watchedSelectedGroups as string[]) || [],
    [watchedSelectedGroups],
  );

  const handleChange = useCallback(
    (checkedValues: string[]) => {
      if (!allGroups) {
        form.setFieldsValue({ groupRefs: checkedValues });
        return;
      }

      const filteredGroupIds = groups?.map((g) => g.id) || [];
      const preservedSelections = currentSelectedGroups.filter(
        (groupId) => !filteredGroupIds.includes(groupId),
      );

      form.setFieldsValue({
        groupRefs: Array.from(new Set([...preservedSelections, ...checkedValues])),
      });
    },
    [form, allGroups, groups, currentSelectedGroups],
  );

  if (loading || !groups?.length) {
    // The field stays registered without options to show, or a save would send an empty list.
    return (
      <>
        <Form.Item name="groupRefs" noStyle />
        <div style={AMC.LIST.EMPTY_STATE}>
          {loading ? UC.LABELS.MESSAGES.LOADING_GROUPS : UC.LABELS.MESSAGES.NO_GROUPS_AVAILABLE}
        </div>
      </>
    );
  }

  const visibleSelectedGroups = currentSelectedGroups.filter((gId) =>
    groups.some((g) => g.id === gId),
  );

  return (
    <Form.Item name="groupRefs" style={{ margin: SPACING.NONE, width: '100%' }}>
      <Checkbox.Group
        value={visibleSelectedGroups}
        onChange={handleChange}
        style={{ width: '100%', display: 'flex', flexDirection: 'column' }}
      >
        <div className="role-list-container" style={AMC.LIST.CONTAINER}>
          {groups.map((group) => {
            const reason = blockedReason?.(group.id);
            return (
              <SelectableListItem
                key={group.id}
                value={group.id}
                disabled={Boolean(reason)}
                disabledReason={reason}
                name={CapitalizeFirstLetter(group.name)}
                description={group.description ? SentenceCase(group.description) : undefined}
                itemStyles={{
                  base: {
                    ...AMC.LIST.ITEM.BASE,
                    ...(reason ? ARC.LIST.ITEM.DISABLED : {}),
                  },
                  hover: reason ? ARC.LIST.ITEM.DISABLED : AMC.LIST.ITEM.HOVER,
                }}
                nameStyles={AMC.LIST.MEMBER_NAME}
                descriptionStyles={AMC.LIST.GROUP_DESCRIPTION}
              />
            );
          })}
        </div>
      </Checkbox.Group>
    </Form.Item>
  );
};

export default UserGroupSelectList;
