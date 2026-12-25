import React, { memo, useCallback, useMemo, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Empty, Tabs, Typography, type TabsProps } from 'antd';
import {
  APP_ROUTES,
  DEFAULT_COLORS,
  EMPTY_CLASS,
  HEADER_LAYOUT,
  Icons,
  SHARED_DETAILS_CONSTANTS,
  SPACING,
} from '../../../constants';
import { LIST_PAGE } from '../../../constants/shared/pages';
import FullPageLoader from '../../../components/display/views/FullPageLoader';
import { DataViewError, PageContainer } from '../../../components/shared';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import { useImageRepository } from '../hooks/useImageRepository';
import type { ImageDetailsState, ImageRepository } from '../models/images';
import { pickedPair } from '../utils/compare';
import { imageName } from '../utils/images';
import ImageHistoryTable from '../components/ImageHistoryTable';
import ImageFacts from '../components/detail/ImageFacts';
import VersionRows from '../components/detail/VersionRows';
import ImageApplications from '../components/detail/ImageApplications';
import ImageCompare from '../components/compare/ImageCompare';
import ImageInspect from '../components/compare/ImageInspect';
import VulnerabilitiesTab from '../components/scan/VulnerabilitiesTab';

const scansOn = (r: ImageRepository): boolean =>
  r.scanning?.available === true && r.scanning.enabled;

const ImagesIcon = Icons.Container;

const TAB_KEYS = {
  VERSIONS: 'versions',
  APPLICATIONS: 'applications',
  VULNERABILITIES: 'vulnerabilities',
  INSPECT: 'inspect',
  COMPARE: 'compare',
  HISTORY: 'history',
} as const;

const TabLabel: React.FC<{ label: string; count?: number }> = ({ label, count }) => (
  <span>
    {label}
    {count === undefined ? null : (
      <span style={{ marginLeft: SPACING.S6, color: DEFAULT_COLORS.TEXT_MUTED }}>{count}</span>
    )}
  </span>
);

// Versions, apps, inspect (one version), compare and history, each rendered the first time its tab opens.
const tabsOf = (
  repository: ImageRepository,
  picked: string[],
  onCompare: (digests: string[]) => void,
  onRefresh: () => void,
): TabsProps['items'] => [
  {
    key: TAB_KEYS.VERSIONS,
    label: <TabLabel label={T.TABS.VERSIONS} count={repository.versions.length} />,
    children: (
      <VersionRows
        versions={repository.versions}
        orderKnown={repository.orderKnown}
        withScans={scansOn(repository)}
        onCompare={onCompare}
      />
    ),
  },
  {
    key: TAB_KEYS.VULNERABILITIES,
    label: <TabLabel label={T.TABS.VULNERABILITIES} />,
    children: (
      <VulnerabilitiesTab repository={repository} onCompare={onCompare} onRefresh={onRefresh} />
    ),
  },
  {
    key: TAB_KEYS.APPLICATIONS,
    label: <TabLabel label={T.TABS.APPLICATIONS} />,
    children: <ImageApplications repository={repository.repository} pulls={repository.pulls} />,
  },
  {
    key: TAB_KEYS.INSPECT,
    label: <TabLabel label={T.TABS.INSPECT} />,
    children: (
      <ImageInspect
        repository={repository.repository}
        versions={repository.versions}
        orderKnown={repository.orderKnown}
      />
    ),
  },
  {
    key: TAB_KEYS.COMPARE,
    label: <TabLabel label={T.TABS.COMPARE} />,
    // A new pick mounts Compare again, on that pair.
    children: (
      <ImageCompare
        key={picked.join()}
        repository={repository.repository}
        versions={repository.versions}
        orderKnown={repository.orderKnown}
        scanning={scansOn(repository)}
        startPair={pickedPair(repository.versions, picked, repository.orderKnown)}
      />
    ),
  },
  {
    key: TAB_KEYS.HISTORY,
    label: <TabLabel label={T.TABS.HISTORY} count={repository.history.length} />,
    children: <ImageHistoryTable history={repository.history} />,
  },
];

const ImageDetailPage: React.FC = memo(() => {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const name = params.get(IMAGES_CONFIG.NAME_PARAM) ?? '';
  const state = useLocation().state as ImageDetailsState | null;
  const { repository, notFound, ambiguous, error, refresh } = useImageRepository(
    state?.repository ?? name,
  );
  const [activeTab, setActiveTab] = useState<string>(TAB_KEYS.VERSIONS);
  const [picked, setPicked] = useState<string[]>([]);
  const compare = useCallback((digests: string[]) => {
    setPicked(digests);
    setActiveTab(TAB_KEYS.COMPARE);
  }, []);
  const tabs = useMemo(
    () => (repository ? tabsOf(repository, picked, compare, refresh) : []),
    [repository, picked, compare, refresh],
  );

  const breadcrumbs = useMemo(
    () => [
      { label: IMAGES_TEXTS.TITLE, onClick: () => navigate(APP_ROUTES.IMAGES) },
      { label: imageName(name) },
    ],
    [name, navigate],
  );

  if (error) {
    return (
      <div style={SHARED_DETAILS_CONSTANTS.STATES.ERROR_CONTAINER}>
        <DataViewError variant="fullPage" title={T.LOAD_FAILED} message={error} onRetry={refresh} />
      </div>
    );
  }
  if (notFound || ambiguous) {
    const text = ambiguous ? T.AMBIGUOUS : T.NOT_FOUND;
    return (
      <PageContainer breadcrumbs={breadcrumbs} gap={LIST_PAGE.CONTENT_GAP_PX}>
        <Empty
          className={EMPTY_CLASS.PAGE}
          image={<ImagesIcon size={32} />}
          description={
            <>
              <Typography.Title level={2}>{text.TITLE}</Typography.Title>
              <Typography.Text>{text.DESCRIPTION}</Typography.Text>
            </>
          }
        />
      </PageContainer>
    );
  }
  // Until the repository is known: the route's spinner, in its place.
  if (!repository) return <FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT} />;

  return (
    <PageContainer breadcrumbs={breadcrumbs} gap={LIST_PAGE.CONTENT_GAP_PX}>
      <ImageFacts repository={repository} />
      <Tabs items={tabs} activeKey={activeTab} onChange={setActiveTab} />
    </PageContainer>
  );
});

ImageDetailPage.displayName = 'ImageDetailPage';

export default ImageDetailPage;
