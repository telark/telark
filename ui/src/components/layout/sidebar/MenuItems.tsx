import { memo } from 'react';
import { useSelector } from 'react-redux';
import { BUTTON_CONFIGS, MENU_LABELS } from '../../../constants';
import {
  selectProtectionPlansEnabled,
  selectRbacEnabled,
} from '../../../features/auth/store/slices/authConfigSlice';
import { useCategoryTabs } from '../../../features/access-and-permissions/categories/hooks';
import SidebarSectionLabel from './SidebarSectionLabel';
import {
  HomeMenuButton,
  ApplicationsMenuButton,
  InsightsMenuButton,
  ImagesMenuButton,
  UsersMenuButton,
  GroupsMenuButton,
  RolesMenuButton,
  CategoriesMenuButton,
  ProtectionPlansMenuButton,
  SettingsMenuButton,
} from './MenuButtons';

interface MenuItemsProps {
  isCollapsed?: boolean;
}

const MenuItems = memo(({ isCollapsed = false }: MenuItemsProps) => {
  const plansEnabled = useSelector(selectProtectionPlansEnabled);
  const rbacEnabled = useSelector(selectRbacEnabled);
  const hasCategories = useCategoryTabs().tabs.length > 0;
  return (
    <nav
      style={{
        width: '100%',
        display: 'flex',
        flexDirection: 'column',
        gap: BUTTON_CONFIGS.SIDEBAR_BUTTON.ITEM_GAP_PX,
      }}
    >
      <HomeMenuButton isCollapsed={isCollapsed} />
      <SidebarSectionLabel label={MENU_LABELS.OPERATIONS} isCollapsed={isCollapsed} />
      <ApplicationsMenuButton isCollapsed={isCollapsed} />
      {plansEnabled && <ProtectionPlansMenuButton isCollapsed={isCollapsed} />}
      <InsightsMenuButton isCollapsed={isCollapsed} />
      <ImagesMenuButton isCollapsed={isCollapsed} />
      <SidebarSectionLabel label={MENU_LABELS.ADMINISTRATION} isCollapsed={isCollapsed} />
      {rbacEnabled && (
        <>
          <UsersMenuButton isCollapsed={isCollapsed} />
          <GroupsMenuButton isCollapsed={isCollapsed} />
          <RolesMenuButton isCollapsed={isCollapsed} />
        </>
      )}
      {hasCategories && <CategoriesMenuButton isCollapsed={isCollapsed} />}
      <SettingsMenuButton isCollapsed={isCollapsed} />
    </nav>
  );
});

MenuItems.displayName = 'MenuItems';

export default MenuItems;
