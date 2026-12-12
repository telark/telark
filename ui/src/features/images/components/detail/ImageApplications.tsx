import React, { memo, useMemo } from 'react';
import { Link } from 'react-router-dom';
import { Empty } from 'antd';
import { DEFAULT_COLORS, TRUNCATED_CELL_STYLE } from '../../../../constants';
import DataTable from '../../../../components/display/table/DataTable';
import ListLoader from '../../../../components/display/views/ListLoader';
import { DataViewError } from '../../../../components/shared';
import { useElementWidth } from '../../../../hooks/layout';
import { fetchRepositoryApplications, type RepositoryApplication } from '../../clients/images';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG } from '../../constants/images';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ImageAppRef, WorkloadPull } from '../../models/images';
import { appLabel, applicationRoute, workloadLabel } from '../../utils/images';
import {
  buildFittedColumns,
  fittingColumns,
  TABLE_CONTAINER_STYLE,
  truncatedCell,
  type ColumnSpec,
} from '../plainColumn';

const C = T.APPS.COLUMNS;
const W = IMAGES_CONFIG.PULL_COLUMN_WIDTHS;
const EMPTY = <Empty description={T.APPS.EMPTY} />;

interface PullRow {
  app: ImageAppRef | null;
  workload: string;
  secrets: string[];
}

type ColumnKey = keyof typeof W;
const COLUMNS: ColumnKey[] = ['APPLICATION', 'WORKLOAD', 'SECRETS'];
const rowKey = (row: PullRow) => `${row.app?.name ?? ''}/${row.workload}`;

const SPECS: ColumnSpec<PullRow, ColumnKey>[] = [
  {
    key: 'APPLICATION',
    label: C.APPLICATION,
    render: (row) =>
      row.app ? (
        <Link to={applicationRoute(row.app.name)} style={TRUNCATED_CELL_STYLE}>
          {appLabel(row.app)}
        </Link>
      ) : (
        truncatedCell(T.APPS.NOT_IN_APP, DEFAULT_COLORS.TEXT_MUTED)
      ),
  },
  { key: 'WORKLOAD', label: C.WORKLOAD, render: (row) => truncatedCell(row.workload) },
  {
    key: 'SECRETS',
    label: C.SECRETS,
    render: (row) =>
      row.secrets.length > 0
        ? truncatedCell(row.secrets.join(', '))
        : truncatedCell(T.APPS.NO_SECRET, DEFAULT_COLORS.TEXT_MUTED),
  },
];

// Each application's workloads that pull the image, then the workloads no application owns.
const pullRowsOf = (apps: RepositoryApplication[], pulls: WorkloadPull[]): PullRow[] => {
  const secretsOf = new Map(pulls.map((pull) => [workloadLabel(pull), pull.secrets]));
  const owned = new Set(apps.flatMap((entry) => entry.workloads));
  return [
    ...apps.flatMap(({ app, workloads }) =>
      workloads.map((workload) => ({ app, workload, secrets: secretsOf.get(workload) ?? [] })),
    ),
    ...pulls
      .filter((pull) => !owned.has(workloadLabel(pull)))
      .map((pull) => ({ app: null, workload: workloadLabel(pull), secrets: pull.secrets })),
  ];
};

// The Applications tab: who pulls the image and with which pull secrets (names only).
const ImageApplications: React.FC<{ repository: string; pulls: WorkloadPull[] }> = memo(
  ({ repository, pulls }) => {
    const { data, error, refresh } = useKeyedRead(
      repository,
      fetchRepositoryApplications,
      T.APPS.LOAD_FAILED,
    );
    const { ref, width } = useElementWidth<HTMLDivElement>();
    const columns = useMemo(
      () => buildFittedColumns(SPECS, fittingColumns(width, W, COLUMNS, []), W, 'WORKLOAD'),
      [width],
    );
    const rows = useMemo(() => (data ? pullRowsOf(data, pulls) : []), [data, pulls]);

    if (error) {
      return (
        <DataViewError
          variant="table"
          title={T.APPS.LOAD_FAILED}
          message={error}
          onRetry={refresh}
        />
      );
    }
    if (!data) {
      return <ListLoader />;
    }
    return (
      <div ref={ref}>
        <DataTable<PullRow>
          columns={columns}
          data={rows}
          rowKey={rowKey}
          className="app-table"
          empty={EMPTY}
          containerStyle={TABLE_CONTAINER_STYLE}
        />
      </div>
    );
  },
);

ImageApplications.displayName = 'ImageApplications';

export default ImageApplications;
