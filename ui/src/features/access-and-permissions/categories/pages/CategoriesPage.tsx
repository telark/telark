import React, { useCallback, useMemo } from 'react';
import { Segmented } from 'antd';
import { useSearchParams } from 'react-router-dom';
import { NoPermissionCard, PageContainer } from '../../../../components/shared';
import { MENU_LABELS } from '../../../../constants';
import { LIST_PAGE } from '../../../../constants/shared/pages';
import { CATEGORIES_CONSTANTS as CC } from '../constants';
import type { CategoryScope } from '../constants';
import { useCategoryPermissions, useCategoryTabs } from '../hooks';
import CategoryListPage from './CategoryListPage';

const CategoriesPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const type = searchParams.get(CC.PAGE.TYPE_PARAM);
  // A type the install does not run has no tab, and a link to one lands on the first tab.
  const { tabs: pageTabs, subtitle } = useCategoryTabs();
  const tabOptions = useMemo(
    () => pageTabs.map(({ value, label }) => ({ value, label })),
    [pageTabs],
  );
  const tab = pageTabs.find(({ value }) => value === type) ?? pageTabs[0];
  const { canView, viewPermission } = useCategoryPermissions(tab.value);

  const onChange = useCallback(
    (next: CategoryScope) => setSearchParams({ [CC.PAGE.TYPE_PARAM]: next }),
    [setSearchParams],
  );
  const tabs = useMemo(
    () => (
      <div className="tk-scroll-hidden" style={{ overflowX: 'auto' }}>
        <Segmented<CategoryScope> value={tab.value} onChange={onChange} options={tabOptions} />
      </div>
    ),
    [tab.value, onChange, tabOptions],
  );

  if (!canView) {
    return (
      <PageContainer
        title={MENU_LABELS.CATEGORIES}
        subtitle={subtitle}
        gap={LIST_PAGE.CONTENT_GAP_PX}
      >
        {tabs}
        <NoPermissionCard featureName={tab.featureName} permission={viewPermission} />
      </PageContainer>
    );
  }

  // Keyed so sorting, paging and open panels never carry over to another type.
  return (
    <CategoryListPage
      key={tab.value}
      scope={tab.value}
      scopeLabel={tab.label}
      subtitle={subtitle}
      tabs={tabs}
    />
  );
};

export default CategoriesPage;
