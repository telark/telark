import React, { memo, useCallback } from 'react';
import { App as AntdApp } from 'antd';
import { useSelector } from 'react-redux';
import { SETTINGS_CONSTANTS } from '../../constants';
import { useProfileUser } from './hooks/useProfileUser';
import { useEditProfile } from './hooks/useEditProfile';
import ProfilePhotoCard from './components/ProfilePhotoCard';
import ProfileDetailsCard from './components/ProfileDetailsCard';
import EditProfilePanel from './components/EditProfilePanel';
import AdminPasswordForm from './components/AdminPasswordForm';
import { selectRbacEnabled } from '../../../auth/store/slices/authConfigSlice';
import { updateUser } from '../../../access-and-permissions/users/clients';
import { setCurrentUser } from '../../../auth/utils/session/user';
import { PROFILE_SECTION_CONSTANTS } from './constants';
import type { UserAvatar } from '../../../access-and-permissions/users/models';

const { CONTENT } = SETTINGS_CONSTANTS;
const { LABELS } = PROFILE_SECTION_CONSTANTS;

const ProfileSectionContent: React.FC = memo(() => {
  const { message } = AntdApp.useApp();
  const { currentUser, refetch } = useProfileUser();
  const rbacEnabled = useSelector(selectRbacEnabled);
  const handleAvatarChange = useCallback(
    async (avatar: UserAvatar) => {
      if (!currentUser?.id) return;
      try {
        const response = await updateUser(currentUser.id, { avatar });
        if (response?.data) {
          setCurrentUser(response.data);
          await refetch(response.data);
          message.success(LABELS.AVATAR_UPDATE_SUCCESS);
        } else {
          message.error(LABELS.AVATAR_UPDATE_ERROR);
        }
      } catch {
        message.error(LABELS.AVATAR_UPDATE_ERROR);
      }
    },
    [currentUser, refetch, message],
  );
  const {
    panelOpen,
    openEditPanel,
    closeEditPanel,
    form,
    submitting,
    hasFormErrors,
    hasChanges,
    handleSubmit,
    handleValuesChange,
    handleFieldsChange,
    initialValues,
    usernameRules,
    fullnameRules,
    emailRules,
  } = useEditProfile({ currentUser, refetch });

  return (
    <>
      <ProfilePhotoCard user={currentUser} onAvatarChange={handleAvatarChange} />
      <div style={{ marginTop: CONTENT.GAP_BETWEEN_CARDS }}>
        <ProfileDetailsCard user={currentUser} onEditClick={openEditPanel} />
      </div>
      {!rbacEnabled && (
        <div style={{ marginTop: CONTENT.GAP_BETWEEN_CARDS }}>
          <AdminPasswordForm />
        </div>
      )}
      <EditProfilePanel
        open={panelOpen}
        onClose={closeEditPanel}
        form={form}
        onSubmit={handleSubmit}
        onValuesChange={handleValuesChange}
        onFieldsChange={handleFieldsChange}
        submitting={submitting}
        hasFormErrors={hasFormErrors}
        hasChanges={hasChanges}
        emailLocked={currentUser?.bootstrap === true}
        initialValues={initialValues}
        usernameRules={usernameRules}
        fullnameRules={fullnameRules}
        emailRules={emailRules}
      />
    </>
  );
});

ProfileSectionContent.displayName = 'ProfileSectionContent';

export default ProfileSectionContent;
