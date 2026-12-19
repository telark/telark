import React, { memo, useMemo } from 'react';
import { EMPTY_VALUE } from '../../../constants';
import { DateAndAge } from '../../../components/display/details';
import DataTable from '../../../components/display/table/DataTable';
import { useElementWidth } from '../../../hooks/layout';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG } from '../constants/images';
import type { DigestEvent } from '../models/images';
import { isoFromUnix, workloadLabel } from '../utils/images';
import { SectionEmpty } from './compare/CompareParts';
import DigestText from './DigestText';
import { TagMovedPill } from './ImagesTable';
import {
  buildFittedColumns,
  fittingColumns,
  TABLE_CONTAINER_STYLE,
  truncatedCell,
  type ColumnSpec,
} from './plainColumn';

const C = T.HISTORY_COLUMNS;
const W = IMAGES_CONFIG.HISTORY_COLUMN_WIDTHS;
const rowKey = (e: DigestEvent) => `${e.at}/${workloadLabel(e)}/${e.container}/${e.to}`;

type ColumnKey = keyof typeof W;

const SPECS: ColumnSpec<DigestEvent, ColumnKey>[] = [
  { key: 'WHEN', label: C.WHEN, render: (e) => <DateAndAge date={isoFromUnix(e.at)} /> },
  { key: 'WORKLOAD', label: C.WORKLOAD, render: (e) => truncatedCell(workloadLabel(e)) },
  { key: 'CONTAINER', label: C.CONTAINER, render: (e) => truncatedCell(e.container) },
  { key: 'TAG', label: C.TAG, render: (e) => (e.tag ? truncatedCell(e.tag) : EMPTY_VALUE) },
  { key: 'FROM', label: C.FROM, render: (e) => <DigestText digest={e.from} /> },
  { key: 'TO', label: C.TO, render: (e) => <DigestText digest={e.to} /> },
  { key: 'TAG_MOVED', label: C.TAG_MOVED, render: (e) => (e.tagMoved ? <TagMovedPill /> : null) },
];

// Most important first; the last ones drop out first when the table runs out of room.
const REQUIRED_COLUMNS: ColumnKey[] = ['WHEN', 'WORKLOAD', 'TO'];
const OPTIONAL_COLUMNS: ColumnKey[] = ['TAG_MOVED', 'TAG', 'FROM', 'CONTAINER'];

const HistoryRows: React.FC<{ history: DigestEvent[] }> = ({ history }) => {
  const { ref, width } = useElementWidth<HTMLDivElement>();
  const columns = useMemo(
    () =>
      buildFittedColumns(
        SPECS,
        fittingColumns(width, W, REQUIRED_COLUMNS, OPTIONAL_COLUMNS),
        W,
        'WORKLOAD',
      ),
    [width],
  );
  return (
    <div ref={ref}>
      <DataTable<DigestEvent>
        columns={columns}
        data={history}
        rowKey={rowKey}
        className="app-table"
        containerStyle={TABLE_CONTAINER_STYLE}
      />
    </div>
  );
};

// Newest first, as discovery stores them.
const ImageHistoryTable: React.FC<{ history: DigestEvent[] }> = memo(({ history }) =>
  history.length === 0 ? (
    <SectionEmpty title={T.HISTORY_EMPTY.TITLE} description={T.HISTORY_EMPTY.DESCRIPTION} />
  ) : (
    <HistoryRows history={history} />
  ),
);

ImageHistoryTable.displayName = 'ImageHistoryTable';

export default ImageHistoryTable;
