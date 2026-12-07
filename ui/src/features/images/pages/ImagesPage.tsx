import React, { memo, useCallback, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Empty, Typography } from 'antd';
import { SearchOutlined, WarningOutlined } from '@ant-design/icons';
import {
  APP_ROUTES,
  DEFAULT_COLORS,
  EMPTY_CLASS,
  FONT_SIZE,
  Icons,
  SPACING,
} from '../../../constants';
import { LIST_PAGE } from '../../../constants/shared/pages';
import { PageLayout } from '../../../components/display/views';
import { ListToolbar } from '../../../components/display/toolbar';
import { PageContainer } from '../../../components/shared';
import { FilterPanel } from '../../../components/display/panels/filter';
import type { FilterField } from '../../../components/display/panels/filter/FilterPanel';
import type { PageLayoutConfig } from '../../../interfaces/layout/page';
import { useElementWidth } from '../../../hooks/layout';
import { sortData, useSortState } from '../../../utils/layout/sort';
import {
  buildFilterChips,
  hasAnyAppliedFilter,
  removeFilterChip,
  splitFilterChips,
} from '../../../utils/layout/filters';
import {
  IMAGE_FILTER_DEFAULTS,
  IMAGE_FILTER_KEYS,
  IMAGE_SORT_KEYS,
  IMAGES_CONFIG,
  IMAGES_TEXTS as T,
} from '../constants/images';
import { useImages } from '../hooks/useImages';
import type { ImageInventory, RepositorySummary } from '../models/images';
import {
  IMAGE_SORT_FIELDS,
  buildImageColumns,
  fittingImageColumns,
} from '../components/ImagesTable';
import { filterRepositories, namespacesOf } from '../utils/images';

const ImagesIcon = Icons.Container;
const rowKey = (row: RepositorySummary) => row.repository;
const NO_MATCH = <Empty description={T.NO_MATCH} />;
const NO_ROWS: RepositorySummary[] = [];

const truncatedStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: SPACING.SM,
  minHeight: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX,
  fontSize: FONT_SIZE.MD,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
};

export const imageDetailsRoute = (repository: string): string =>
  `${APP_ROUTES.IMAGE_DETAILS}?${new URLSearchParams({ [IMAGES_CONFIG.NAME_PARAM]: repository }).toString()}`;

// First collection, inventory off or nothing running: a page of its own under an empty toolbar.
interface StateCopy {
  readonly TITLE: string;
  readonly DESCRIPTION: string;
}

const ImagesStatePage: React.FC<{ copy: StateCopy }> = ({ copy }) => (
  <PageContainer title={T.TITLE} subtitle={T.SUBTITLE} gap={LIST_PAGE.CONTENT_GAP_PX}>
    <div aria-hidden style={{ height: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX }} />
    <ListToolbar
      countSuffix={T.COUNT_SUFFIX}
      compactWidth={IMAGES_CONFIG.TOOLBAR_COMPACT_WIDTH}
      toolbars={[]}
    />
    <div style={{ marginTop: LIST_PAGE.CONTENT_OFFSET_PX }}>
      <Empty
        className={EMPTY_CLASS.PAGE}
        image={<ImagesIcon size={32} />}
        description={
          <>
            <Typography.Title level={2}>{copy.TITLE}</Typography.Title>
            <Typography.Text>{copy.DESCRIPTION}</Typography.Text>
          </>
        }
      />
    </div>
  </PageContainer>
);

const stateCopyOf = (inventory: ImageInventory | null): StateCopy | null => {
  if (!inventory) return null;
  if (!inventory.enabled) return T.OFF;
  if (inventory.collectedAt === 0) return T.COLLECTING;
  return inventory.repositories.length === 0 ? T.EMPTY : null;
};

const ImagesPage: React.FC = memo(() => {
  const navigate = useNavigate();
  const { inventory, loaded, error, refresh } = useImages();
  const { ref, width } = useElementWidth<HTMLDivElement>();
  const { sortKey, sortOrder, handleSort } = useSortState({
    defaultSortKey: IMAGE_SORT_KEYS.REPOSITORY,
    defaultSortOrder: 'asc',
  });
  const [search, setSearch] = useState('');
  const [filters, setFilters] = useState<Record<string, unknown>>({});
  const [filterPanelOpen, setFilterPanelOpen] = useState(false);
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState<number>(IMAGES_CONFIG.PAGE_SIZE);

  const rows = inventory?.repositories ?? NO_ROWS;
  const sorted = useMemo(
    () =>
      sortData(filterRepositories(rows, filters, search), sortKey, sortOrder, IMAGE_SORT_FIELDS),
    [rows, filters, search, sortKey, sortOrder],
  );
  const lastPage = Math.max(1, Math.ceil(sorted.length / pageSize));
  const page = Math.min(currentPage, lastPage);
  const pageRows = useMemo(
    () => sorted.slice((page - 1) * pageSize, page * pageSize),
    [sorted, page, pageSize],
  );

  const applyFilters = useCallback((next: Record<string, unknown>) => {
    setFilters(next);
    setCurrentPage(1);
  }, []);
  const handleSearch = useCallback((value: string) => {
    setSearch(value);
    setCurrentPage(1);
  }, []);
  const openDetails = useCallback(
    (row: RepositorySummary) => navigate(imageDetailsRoute(row.repository)),
    [navigate],
  );

  const filterFields: FilterField[] = useMemo(
    () => [
      {
        key: IMAGE_FILTER_KEYS.NAMESPACE,
        label: T.FILTER.BY_NAMESPACE,
        type: 'multiSelect',
        multiSelectOptions: namespacesOf(rows).map((ns) => ({ value: ns, label: ns })),
      },
      {
        key: IMAGE_FILTER_KEYS.TAG_MOVED,
        label: T.FILTER.BY_TAG_MOVED,
        type: 'dropdown',
        dropdownOptions: [T.FILTER.ANY, T.FILTER.MOVED, T.FILTER.NOT_MOVED].map((v) => ({
          value: v,
          label: v,
        })),
      },
    ],
    [rows],
  );
  const chips = useMemo(
    () => splitFilterChips(buildFilterChips(filters, IMAGE_FILTER_DEFAULTS)),
    [filters],
  );

  const columns = useMemo(
    () =>
      buildImageColumns(
        // The sort always has a key: it starts on the repository and a header click only swaps it.
        { activeSortKey: String(sortKey), sortOrder, onSort: handleSort },
        fittingImageColumns(width),
      ),
    [sortKey, sortOrder, handleSort, width],
  );

  const stateCopy = stateCopyOf(inventory);
  if (stateCopy) return <ImagesStatePage copy={stateCopy} />;

  const config: PageLayoutConfig<RepositorySummary> = {
    title: T.TITLE,
    subtitle: T.SUBTITLE,
    tabs: (
      <div ref={ref} style={truncatedStyle}>
        {inventory?.truncated ? (
          <>
            <WarningOutlined style={{ color: DEFAULT_COLORS.WARNING_TEXT }} />
            {T.TRUNCATED}
          </>
        ) : null}
      </div>
    ),
    listToolbar: {
      totalCount: sorted.length,
      countSuffix: T.COUNT_SUFFIX,
      compactWidth: IMAGES_CONFIG.TOOLBAR_COMPACT_WIDTH,
      onOpenFilters: () => setFilterPanelOpen(true),
      filterChips: chips.visible,
      overflowChipsCount: chips.overflowCount,
      onRemoveFilterChip: (key, value) => applyFilters(removeFilterChip(filters, key, value)),
      hasActiveFilters: hasAnyAppliedFilter(filters, IMAGE_FILTER_DEFAULTS),
      onClearAllFilters: () => applyFilters({}),
      toolbars: [
        {
          search: { placeholder: T.SEARCH_PLACEHOLDER, value: search, onChange: handleSearch },
          buttons: [
            { key: 'search', label: T.SEARCH_BUTTON, icon: <SearchOutlined />, variant: 'ghost' },
          ],
        },
      ],
    },
    columns,
    data: pageRows,
    rowKey,
    pagination: {
      currentPage: page,
      pageSize,
      total: sorted.length,
      onPageChange: setCurrentPage,
      onPageSizeChange: (size) => {
        setPageSize(size);
        setCurrentPage(1);
      },
      pageSizeOptions: [...IMAGES_CONFIG.PAGE_SIZE_OPTIONS],
    },
    onRowClick: openDetails,
    empty: NO_MATCH,
    loaded,
    fullPageLoading: true,
    error,
    onRetry: refresh,
  };

  return (
    <>
      <PageLayout config={config} />
      <FilterPanel
        open={filterPanelOpen}
        onClose={() => setFilterPanelOpen(false)}
        fields={filterFields}
        value={filters}
        onFilterChange={applyFilters}
        onApply={(next) => {
          applyFilters(next);
          setFilterPanelOpen(false);
        }}
        onReset={() => applyFilters({})}
      />
    </>
  );
});

ImagesPage.displayName = 'ImagesPage';

export default ImagesPage;
