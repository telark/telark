import React, { memo, useMemo, useState } from 'react';
import { Select } from 'antd';
import { SPACING } from '../../../../constants';
import { fetchImageComparison } from '../../clients/images';
import { COMPARE_TEXTS as CT } from '../../constants/compare';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ImageComparison } from '../../models/compare';
import type { ImageVersion } from '../../models/images';
import {
  compareQuery,
  defaultVersion,
  spanCaption,
  versionGroups,
  versionLabel,
  versionOptions,
} from '../../utils/compare';
import CompareCharts from './CompareCharts';
import { VersionMirror } from './CompareMirror';
import { controlsStyle, Field, Notes, UsageResult, WorkloadField } from './CompareParts';

export interface ImageInspectProps {
  repository: string;
  versions: ImageVersion[];
  orderKnown: boolean;
}

const TEXTS = {
  loadFailed: CT.SINGLE.LOAD_FAILED,
  off: CT.SINGLE.OFF_DESCRIPTION,
  noData: CT.SINGLE.NO_DATA,
};

const hasHours = (data: ImageComparison): boolean => data.sides.a.hours > 0;

const VersionBody: React.FC<{ data: ImageComparison; label: string }> = memo(({ data, label }) => {
  const groups = useMemo(() => versionGroups(data.sides.a), [data]);
  const head = useMemo(
    () => ({ label, caption: spanCaption(data.sides.a), health: data.sides.a.health }),
    [data, label],
  );
  const labels = useMemo(() => ({ a: label }), [label]);
  return (
    <>
      <Notes data={data} />
      <VersionMirror head={head} groups={groups} />
      <CompareCharts data={data} labels={labels} />
    </>
  );
});

VersionBody.displayName = 'VersionBody';

// The Inspect tab: every row the Compare tab shows, for one version alone.
export const ImageInspect: React.FC<ImageInspectProps> = memo(
  ({ repository, versions, orderKnown }) => {
    const [index, setIndex] = useState(() => defaultVersion(versions, orderKnown));
    const [workload, setWorkload] = useState('');
    const version = versions[index];
    const query = compareQuery(repository, version.digest, '', workload);
    const { data, notFound, error, refresh } = useKeyedRead(
      query,
      fetchImageComparison,
      CT.SINGLE.LOAD_FAILED,
    );
    const label = versionLabel(version);
    // Another version may not run the chosen workload, so it goes back to discovery's pick.
    const choose = (next: number) => {
      setIndex(next);
      setWorkload('');
    };
    const renderBody = (read: ImageComparison) => <VersionBody data={read} label={label} />;

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XL }}>
        <div style={controlsStyle}>
          <Field label={CT.SINGLE.VERSION}>
            <Select
              aria-label={CT.SINGLE.VERSION}
              value={index}
              options={versionOptions(versions)}
              onChange={choose}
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
          hasData={hasHours}
          renderBody={renderBody}
        />
      </div>
    );
  },
);

ImageInspect.displayName = 'ImageInspect';

export default ImageInspect;
