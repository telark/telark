import { useMemo } from 'react';
import { useSelector } from 'react-redux';
import {
  selectProtectionPlansEnabled,
  selectRbacEnabled,
} from '../../../auth/store/slices/authConfigSlice';
import { CATEGORIES_CONSTANTS as CC } from '../constants';

const subtitleFor = (rbacEnabled: boolean, plansEnabled: boolean): string => {
  if (!rbacEnabled) return CC.PAGE.SUBTITLES.PLANS;
  return plansEnabled ? CC.PAGE.SUBTITLES.ALL : CC.PAGE.SUBTITLES.RBAC;
};

/** The category types this install offers: groups and roles with RBAC, the plan types with protection plans. */
export const useCategoryTabs = () => {
  const rbacEnabled = useSelector(selectRbacEnabled);
  const plansEnabled = useSelector(selectProtectionPlansEnabled);
  return useMemo(
    () => ({
      tabs: CC.PAGE.TABS.filter(({ requires }) =>
        requires === 'rbac' ? rbacEnabled : plansEnabled,
      ),
      subtitle: subtitleFor(rbacEnabled, plansEnabled),
    }),
    [rbacEnabled, plansEnabled],
  );
};
