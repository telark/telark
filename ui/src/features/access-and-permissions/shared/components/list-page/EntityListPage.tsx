import type { ComponentProps, ReactNode } from 'react';
import { PageLayout } from '../../../../../components/display/views';
import { FilterPanel } from '../../../../../components/display/panels/filter';
import ActionConfirmModal from '../../../../../components/display/modal/confirm/ActionConfirmModal';
import { DEFAULT_COLORS, HEADER_LAYOUT } from '../../../../../constants';
import type { PageLayoutConfig } from '../../../../../interfaces/layout/page';

interface EntityListPageProps<T> {
  pageConfig: PageLayoutConfig<T>;
  filter: ComponentProps<typeof FilterPanel>;
  bulkDelete: Omit<ComponentProps<typeof ActionConfirmModal>, 'action' | 'danger'>;
  /** The feature's slide-out panels. */
  children: ReactNode;
  /** Panels rendered after the filter panel, so they stack above it. */
  afterFilter?: ReactNode;
}

/** The groups, roles and users list: table, panels, filter panel and bulk-delete confirmation. */
export const EntityListPage = <T,>({
  pageConfig,
  filter,
  bulkDelete,
  children,
  afterFilter,
}: Readonly<EntityListPageProps<T>>) => (
  <div style={{ background: DEFAULT_COLORS.PAGE_BG, minHeight: HEADER_LAYOUT.MIN_HEIGHT }}>
    <PageLayout config={pageConfig} />
    {children}
    <FilterPanel {...filter} />
    {afterFilter}
    {bulkDelete.open && <ActionConfirmModal {...bulkDelete} action="delete" danger />}
  </div>
);
