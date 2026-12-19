import React, { memo, useCallback, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Empty, Typography } from 'antd';
import {
  AppstoreOutlined,
  SearchOutlined,
  UnorderedListOutlined,
  WarningOutlined,
} from '@ant-design/icons';
import { DEFAULT_COLORS, EMPTY_CLASS, FONT_SIZE, Icons, SPACING } from '../../../constants';
import { LIST_PAGE } from '../../../constants/shared/pages';
import { PageLayout } from '../../../components/display/views';
import { ListToolbar } from '../../../components/display/toolbar';
import { FancySpinner } from '../../../components/animation';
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
import { SCAN_TEXTS, SEVERITIES } from '../constants/scan';
import { useImages } from '../hooks/useImages';
import { useImagesView } from '../hooks/useImagesView';
import type { ImageInventory, RepositorySummary } from '../models/images';
import {
  IMAGE_SORT_FIELDS,
  buildImageColumns,
  fittingImageColumns,
} from '../components/ImagesTable';
import ImageCards from '../components/ImageCards';
import {
  appLabel,
  applicationsOf,
  filterRepositories,
  imageDetailsRoute,
  imageDetailsState,
  namespacesOf,
} from '../utils/images';

const ImagesIcon = Icons.Container;
const rowKey = (row: RepositorySummary) => row.repository;
const NO_MATCH = <Empty description={T.NO_MATCH} />;
const NO_ROWS: RepositorySummary[] = [];
// The toggle shows the view a click switches to.
const VIEW_TOGGLE = {
  packages: { next: 'ledger', label: T.VIEW.TO_LEDGER, icon: <UnorderedListOutlined /> },
  ledger: { next: 'packages', label: T.VIEW.TO_PACKAGES, icon: <AppstoreOutlined /> },
} as const;

// The row that says the inventory was cut short.
const truncatedNoticeStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: SPACING.SM,
  minHeight: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX,
  fontSize: FONT_SIZE.MD,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
};

interface StateCopy {
  readonly TITLE: string;
  readonly DESCRIPTION: string;
}

// The spinner takes the title's bottom margin on the row, so the two center on each other.
const LOADING_TITLE_ROW: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  gap: SPACING.SM,
  marginBottom: SPACING.SM,
};
const LOADING_TITLE: React.CSSProperties = { margin: 0 };

// First collection, inventory off or nothing running: a page of its own under an empty toolbar.
const ImagesStatePage: React.FC<{ copy: StateCopy; loading: boolean }> = ({ copy, loading }) => (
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
            {loading ? (
              <div style={LOADING_TITLE_ROW}>
                <FancySpinner size={IMAGES_CONFIG.COLLECTING_SPINNER_SIZE} />
                <Typography.Title level={2} style={LOADING_TITLE}>
                  {copy.TITLE}
                </Typography.Title>
              </div>
            ) : (
              <Typography.Title level={2}>{copy.TITLE}</Typography.Title>
            )}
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
  const [view, setView] = useImagesView();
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
    ({ repository }: RepositorySummary) =>
      navigate(imageDetailsRoute(repository), { state: imageDetailsState(repository) }),
    [navigate],
  );

  const withScans = inventory?.scanning?.available === true && inventory.scanning.enabled;
  const filterFields: FilterField[] = useMemo(
    () => [
      {
        key: IMAGE_FILTER_KEYS.NAMESPACE,
        label: T.FILTER.BY_NAMESPACE,
        type: 'multiSelect',
        multiSelectOptions: namespacesOf(rows).map((ns) => ({ value: ns, label: ns })),
      },
      {
        key: IMAGE_FILTER_KEYS.APPLICATION,
        label: T.FILTER.BY_APPLICATION,
        type: 'multiSelect',
        multiSelectOptions: applicationsOf(rows).map((app) => ({
          value: app.name,
          label: appLabel(app),
        })),
      },
      // Nothing to filter on while no version carries a scan.
      ...(withScans
        ? [
            {
              key: IMAGE_FILTER_KEYS.SEVERITY,
              label: T.FILTER.BY_SEVERITY,
              type: 'multiSelect' as const,
              multiSelectOptions: SEVERITIES.map((s) => ({
                value: SCAN_TEXTS.SEVERITY[s],
                label: SCAN_TEXTS.SEVERITY[s],
              })),
            },
          ]
        : []),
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
    [rows, withScans],
  );
  const chips = useMemo(
    () => splitFilterChips(buildFilterChips(filters, IMAGE_FILTER_DEFAULTS)),
    [filters],
  );

  const withHealth = useMemo(() => rows.some((row) => row.health), [rows]);
  const columns = useMemo(
    () =>
      buildImageColumns(
        // The sort always has a key: it starts on the repository and a header click only swaps it.
        { activeSortKey: String(sortKey), sortOrder, onSort: handleSort },
        fittingImageColumns(width, withHealth, withScans),
      ),
    [sortKey, sortOrder, handleSort, width, withHealth, withScans],
  );
  const cards = useMemo(
    () =>
      view === 'packages' ? (
        <ImageCards rows={pageRows} withScans={withScans} onOpen={openDetails} />
      ) : undefined,
    [view, pageRows, openDetails, withScans],
  );

  const stateCopy = stateCopyOf(inventory);
  if (stateCopy) return <ImagesStatePage copy={stateCopy} loading={stateCopy === T.COLLECTING} />;

  const config: PageLayoutConfig<RepositorySummary> = {
    title: T.TITLE,
    subtitle: T.SUBTITLE,
    tabs: (
      <div ref={ref} style={truncatedNoticeStyle}>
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
            {
              key: 'view',
              label: VIEW_TOGGLE[view].label,
              icon: VIEW_TOGGLE[view].icon,
              variant: 'ghost',
              iconOnly: true,
              onClick: () => setView(VIEW_TOGGLE[view].next),
            },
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
    content: cards,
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
