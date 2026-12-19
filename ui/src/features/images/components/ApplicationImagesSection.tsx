import React, { memo, useMemo } from 'react';
import { Link } from 'react-router-dom';
import { ConfigProvider, Empty, Tag } from 'antd';
import { TAG_CLASS, TRUNCATED_CELL_STYLE } from '../../../constants';
import { FancySpinner } from '../../../components/animation';
import DataTable from '../../../components/display/table/DataTable';
import { DataViewError, NoPermissionCard } from '../../../components/shared';
import { useElementWidth } from '../../../hooks/layout';
import { usePermission } from '../../auth/hooks/permissions/permissionEngine';
import SettingsCard from '../../settings/components/SettingsCard';
import {
  APP_IMAGES_COLUMN_WIDTHS as W,
  APP_IMAGES_TEXTS as T,
  IMAGE_DETAIL_TEXTS,
  IMAGES_PERMISSIONS,
} from '../constants/images';
import { useApplicationImages } from '../hooks/useApplicationImages';
import type { ApplicationContainer } from '../models/images';
import { imageDetailsRoute, imageDetailsState, workloadLabel } from '../utils/images';
import { ScanCell } from './scan/ScanCells';
import DigestText from './DigestText';
import {
  buildFittedColumns,
  fittingColumns,
  TABLE_CONTAINER_STYLE,
  TABLE_ON_CARD_THEME,
  truncatedCell,
  type ColumnSpec,
} from './plainColumn';

const C = T.COLUMNS;
const EMPTY = <Empty description={T.EMPTY} />;
const NO_CONTAINERS: ApplicationContainer[] = [];

type ColumnKey = keyof typeof W;
const REQUIRED_COLUMNS: ColumnKey[] = ['WORKLOAD', 'CONTAINER', 'TAG'];
// Most important first; the last ones drop out first when the table runs out of room.
const OPTIONAL_COLUMNS: ColumnKey[] = ['VULNERABILITIES', 'DIGEST', 'PODS'];
const WITHOUT_SCANS = OPTIONAL_COLUMNS.filter((key) => key !== 'VULNERABILITIES');
const rowKey = (c: ApplicationContainer) => `${workloadLabel(c)}/${c.container}`;
// generateColumn paints each header cell the page color inline, which beats the card theme.
const onCardHeaderCell = () => ({ style: { background: 'transparent' } });

const SPECS: ColumnSpec<ApplicationContainer, ColumnKey>[] = [
  { key: 'WORKLOAD', label: C.WORKLOAD, render: (c) => truncatedCell(workloadLabel(c)) },
  {
    key: 'CONTAINER',
    label: C.CONTAINER,
    // An init container shows the pill alone, its name on hover: the two never fit side by side.
    render: (c) =>
      c.init ? (
        <Tag className={TAG_CLASS.XSMALL} title={c.container}>
          {T.INIT}
        </Tag>
      ) : (
        truncatedCell(c.container)
      ),
  },
  {
    key: 'TAG',
    label: C.TAG,
    render: (c) => (
      <Link
        to={imageDetailsRoute(c.repository)}
        state={imageDetailsState(c.repository)}
        style={TRUNCATED_CELL_STYLE}
        title={c.image}
      >
        {c.tag || IMAGE_DETAIL_TEXTS.NO_TAG}
      </Link>
    ),
  },
  { key: 'DIGEST', label: C.DIGEST, render: (c) => <DigestText digest={c.digest} /> },
  { key: 'VULNERABILITIES', label: C.VULNERABILITIES, render: (c) => <ScanCell scan={c.scan} /> },
  { key: 'PODS', label: C.PODS, render: (c) => c.pods },
];

const ContainerImages: React.FC<{ application: string }> = ({ application }) => {
  const { data, notFound, error, refresh } = useApplicationImages(application);
  const { ref, width } = useElementWidth<HTMLDivElement>();
  const withScans = data?.scanning?.available === true && data.scanning.enabled;
  const columns = useMemo(
    () =>
      buildFittedColumns(
        SPECS,
        fittingColumns(width, W, REQUIRED_COLUMNS, withScans ? OPTIONAL_COLUMNS : WITHOUT_SCANS),
        W,
        'WORKLOAD',
      ).map((column) => ({ ...column, onHeaderCell: onCardHeaderCell })),
    [width, withScans],
  );

  if (error) {
    return (
      <DataViewError variant="table" title={T.LOAD_FAILED} message={error} onRetry={refresh} />
    );
  }
  if (!data && !notFound) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center' }}>
        <FancySpinner size={40} showLabel />
      </div>
    );
  }
  // An application the inventory doesn't know yet runs no image it recorded.
  return (
    <div ref={ref}>
      <ConfigProvider theme={TABLE_ON_CARD_THEME}>
        <DataTable<ApplicationContainer>
          columns={columns}
          data={data?.containers ?? NO_CONTAINERS}
          rowKey={rowKey}
          className="app-table"
          empty={EMPTY}
          containerStyle={TABLE_CONTAINER_STYLE}
        />
      </ConfigProvider>
    </div>
  );
};

// The application detail's per-container images. Without images read it shows the lock state
// in its place, never nothing.
const ApplicationImagesSection: React.FC<{ application: string }> = memo(({ application }) => {
  const canView = usePermission(IMAGES_PERMISSIONS.VIEW.scope, IMAGES_PERMISSIONS.VIEW.level);
  return (
    <SettingsCard title={T.TITLE} description={T.DESCRIPTION}>
      {canView ? (
        <ContainerImages application={application} />
      ) : (
        <NoPermissionCard
          featureName={T.FEATURE_NAME}
          permission={IMAGES_PERMISSIONS.VIEW}
          emptyState
        />
      )}
    </SettingsCard>
  );
});

ApplicationImagesSection.displayName = 'ApplicationImagesSection';

export default ApplicationImagesSection;
