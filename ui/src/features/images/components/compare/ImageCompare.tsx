import React, { memo, useMemo, useState } from 'react';
import { Select } from 'antd';
import { SPACING } from '../../../../constants';
import { fetchImageComparison } from '../../clients/images';
import { COMPARE_TEXTS as CT } from '../../constants/compare';
import { IMAGE_DETAIL_TEXTS as T } from '../../constants/images';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ImageComparison } from '../../models/compare';
import type { ImageVersion } from '../../models/images';
import {
  compareQuery,
  defaultPair,
  mirrorGroups,
  sideCaption,
  verdictSummary,
  versionLabel,
  versionOptions,
  type VersionPair,
} from '../../utils/compare';
import CompareCharts from './CompareCharts';
import CompareMirror from './CompareMirror';
import {
  controlsStyle,
  Field,
  Notes,
  SectionEmpty,
  UsageResult,
  WorkloadField,
} from './CompareParts';
import CompareVerdictLine from './CompareVerdictLine';

export interface ImageCompareProps {
  repository: string;
  versions: ImageVersion[];
  orderKnown: boolean;
  // The pair to open on (indexes into versions), else the newest and the one before it.
  startPair?: VersionPair | null;
}

type Labels = { a: string; b: string };

const TEXTS = { loadFailed: CT.LOAD_FAILED, off: CT.OFF.DESCRIPTION, noData: CT.NO_DATA };

const hasTier = (data: ImageComparison): boolean => data.tier !== 0;

const CompareBody: React.FC<{ data: ImageComparison; labels: Labels }> = memo(
  ({ data, labels }) => {
    const summary = useMemo(() => verdictSummary(data), [data]);
    const groups = useMemo(() => mirrorGroups(data), [data]);
    const heads = useMemo(
      () => ({
        a: {
          label: labels.a,
          caption: sideCaption(CT.BEFORE, data.sides.a),
          health: data.sides.a.health,
        },
        b: {
          label: labels.b,
          caption: sideCaption(CT.AFTER, data.sides.b),
          health: data.sides.b.health,
        },
      }),
      [data, labels],
    );
    return (
      <>
        <Notes data={data} />
        <CompareVerdictLine summary={summary} />
        <CompareMirror heads={heads} groups={groups} />
        <CompareCharts data={data} labels={labels} />
      </>
    );
  },
);

CompareBody.displayName = 'CompareBody';

const ComparePair: React.FC<{
  repository: string;
  versions: ImageVersion[];
  initial: VersionPair;
}> = ({ repository, versions, initial }) => {
  const [pair, setPair] = useState(initial);
  const [workload, setWorkload] = useState('');
  const query = compareQuery(
    repository,
    versions[pair.a].digest,
    versions[pair.b].digest,
    workload,
  );
  const { data, notFound, error, refresh } = useKeyedRead(
    query,
    fetchImageComparison,
    CT.LOAD_FAILED,
  );
  const labels = useMemo(
    () => ({ a: versionLabel(versions[pair.a]), b: versionLabel(versions[pair.b]) }),
    [versions, pair],
  );
  // Another pair may not share the chosen workload, so it goes back to discovery's pick.
  const choose = (side: keyof VersionPair) => (index: number) => {
    setPair((current) => ({ ...current, [side]: index }));
    setWorkload('');
  };
  const renderBody = (comparison: ImageComparison) => (
    <CompareBody data={comparison} labels={labels} />
  );

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XL }}>
      <div style={controlsStyle}>
        <Field label={CT.BEFORE}>
          <Select
            aria-label={CT.BEFORE}
            value={pair.a}
            options={versionOptions(versions, pair.b)}
            onChange={choose('a')}
          />
        </Field>
        <Field label={CT.AFTER}>
          <Select
            aria-label={CT.AFTER}
            value={pair.b}
            options={versionOptions(versions, pair.a)}
            onChange={choose('b')}
          />
        </Field>
        <WorkloadField data={data} chosen={workload} onChange={setWorkload} />
      </div>
      <UsageResult
        data={data}
        notFound={notFound}
        error={error}
        refresh={refresh}
        texts={TEXTS}
        hasData={hasTier}
        renderBody={renderBody}
      />
    </div>
  );
};

// The Compare tab: two versions of the image side by side, with the verdict and the charts.
export const ImageCompare: React.FC<ImageCompareProps> = memo(
  ({ repository, versions, orderKnown, startPair }) => {
    const initial = useMemo(
      () => startPair ?? defaultPair(versions, orderKnown),
      [startPair, versions, orderKnown],
    );
    if (!initial)
      return <SectionEmpty title={T.COMPARE_PLACEHOLDER.TITLE} description={CT.ONE_VERSION} />;
    return <ComparePair repository={repository} versions={versions} initial={initial} />;
  },
);

ImageCompare.displayName = 'ImageCompare';

export default ImageCompare;
