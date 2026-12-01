import React, { useCallback, useMemo } from 'react';
import { Checkbox, Form } from 'antd';
import {
  GROUPS_CONSTANTS as GC,
  ATTACHED_MEMBERS_CONSTANTS as AMC,
  ATTACHED_ROLES_CONSTANTS as ARC,
} from '../../../constants';
import UserAvatar from '../../../../../../components/display/avatars/UserAvatar';
import type { User } from '../../../../users/models';
import { SPACING } from '../../../../../../constants';

interface MemberListProps {
  users: User[] | undefined;
  loading: boolean;
  allUsers?: User[];
  blockedReason?: (userId: string) => string | undefined;
  fieldName?: string;
}

const MemberList: React.FC<MemberListProps> = ({
  users,
  loading,
  allUsers,
  blockedReason,
  fieldName = 'userRefs',
}) => {
  const form = Form.useFormInstance();
  const watchedSelectedUsers = Form.useWatch(fieldName, form);
  const currentSelectedUsers = useMemo(
    () => (watchedSelectedUsers as string[]) || [],
    [watchedSelectedUsers],
  );

  const handleChange = useCallback(
    (checkedValues: string[]) => {
      if (!allUsers) {
        form.setFieldsValue({ [fieldName]: checkedValues });
        return;
      }

      const filteredUserIds = users?.map((user) => user.id) || [];
      const preservedSelections = (currentSelectedUsers as string[]).filter(
        (userId) => !filteredUserIds.includes(userId),
      );

      const mergedSelections = [...preservedSelections, ...checkedValues];
      const uniqueSelections = Array.from(new Set(mergedSelections));
      form.setFieldsValue({ [fieldName]: uniqueSelections });
    },
    [form, allUsers, users, currentSelectedUsers, fieldName],
  );

  if (loading || !users?.length) {
    // The field stays registered without options to show, or a save would send an empty list.
    return (
      <>
        <Form.Item name={fieldName} noStyle />
        <div style={AMC.LIST.EMPTY_STATE}>
          {loading ? GC.LABELS.MESSAGES.LOADING_MEMBERS : GC.LABELS.MESSAGES.NO_MEMBERS_AVAILABLE}
        </div>
      </>
    );
  }

  const filteredSelectedUsers = (currentSelectedUsers as string[]).filter((userId) =>
    users.some((user) => user.id === userId),
  );

  return (
    <div style={{ width: '100%' }}>
      <Form.Item name={fieldName} style={{ margin: SPACING.NONE, width: '100%' }}>
        <Checkbox.Group
          style={{ width: '100%', display: 'flex', flexDirection: 'column' }}
          value={filteredSelectedUsers}
          onChange={handleChange}
        >
          <div className="role-list-container" style={AMC.LIST.CONTAINER}>
            {users.map((user) => {
              const reason = blockedReason?.(user.id);
              // The reason stays readable: only what it explains dims.
              const dim = reason ? ARC.LIST.ITEM.DIMMED : undefined;
              return (
                <div
                  key={user.id}
                  style={{
                    ...AMC.LIST.ITEM.BASE,
                    ...(reason ? ARC.LIST.ITEM.DISABLED : {}),
                  }}
                  onMouseEnter={(e) => {
                    if (!reason) Object.assign(e.currentTarget.style, AMC.LIST.ITEM.HOVER);
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.background = AMC.LIST.ITEM.BASE.background;
                    e.currentTarget.style.borderColor = AMC.LIST.ITEM.BASE.border;
                  }}
                >
                  <Checkbox
                    value={user.id}
                    style={{ margin: SPACING.NONE, width: '100%' }}
                    disabled={Boolean(reason)}
                  >
                    <div style={AMC.LIST.MEMBER_CONTENT}>
                      <div style={{ ...AMC.LIST.MEMBER_AVATAR_CONTAINER, ...dim }}>
                        <UserAvatar avatar={user.avatar} username={user.username} size={32} />
                      </div>
                      <div style={AMC.LIST.MEMBER_INFO}>
                        <div style={{ ...AMC.LIST.MEMBER_NAME, ...dim }}>{user.username}</div>
                        {user.email && (
                          <div style={{ ...AMC.LIST.MEMBER_EMAIL, ...dim }}>{user.email}</div>
                        )}
                        {reason ? <div style={AMC.LIST.MEMBER_EMAIL}>{reason}</div> : null}
                      </div>
                    </div>
                  </Checkbox>
                </div>
              );
            })}
          </div>
        </Checkbox.Group>
      </Form.Item>
    </div>
  );
};

export default MemberList;
