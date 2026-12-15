import React, { memo, useMemo, useState } from 'react';
import { Select } from 'antd';
import { fetchImageComparison } from '../../clients/images';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import { useSectionsView } from '../../hooks/useSectionsView';
import type { ImageComparison } from '../../models/compare';
import type { ImageVersion } from '../../models/images';
import {
  CHARTS_GROUP,
  compareQuery,
  defaultVersion,
  spanCaption,
  versionGroups,
  versionLabel,
  versionOptions,
} from '../../utils/compare';
import CompareCharts from './CompareCharts';
import { VersionMirror } from './CompareMirror';
import {
  controlsStyle,
  DisplaySwitch,
  Field,
  Notes,
  SectionTabs,
  stackStyle,
  UsageResult,
  WorkloadField,
} from './CompareParts';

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

// Every group with the charts, or the one group a tab shows.
const VersionBody: React.FC<{ data: ImageComparison; label: string; group?: string }> = memo(
  ({ data, label, group }) => {
    const groups = useMemo(
      () => versionGroups(data.sides.a).filter(({ key }) => group === undefined || key === group),
      [data, group],
    );
    const head = useMemo(
      () => ({ label, caption: spanCaption(data.sides.a), health: data.sides.a.health }),
      [data, label],
    );
    const labels = useMemo(() => ({ a: label }), [label]);
    return (
      <>
        <Notes data={data} />
        <VersionMirror head={head} groups={groups} />
        {group === undefined || group === CHARTS_GROUP ? (
          <CompareCharts data={data} labels={labels} />
        ) : null}
      </>
    );
  },
);

VersionBody.displayName = 'VersionBody';

// The Inspect tab: every row the Compare tab shows, for one version alone.
export const ImageInspect: React.FC<ImageInspectProps> = memo(
  ({ repository, versions, orderKnown }) => {
    const [index, setIndex] = useState(() => defaultVersion(versions, orderKnown));
    const [workload, setWorkload] = useState('');
    const [view, setView] = useSectionsView(CC.INSPECT_VIEW_STORAGE_KEY);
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
    const usage = (group?: string) => (
      <UsageResult
        data={data}
        notFound={notFound}
        error={error}
        refresh={refresh}
        texts={TEXTS}
        hasData={hasHours}
        renderBody={(read) => <VersionBody data={read} label={label} group={group} />}
      />
    );

    return (
      <div style={stackStyle}>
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
          <DisplaySwitch view={view} onChange={setView} />
        </div>
        {view === 'tabs' ? <SectionTabs renderUsage={usage} /> : usage()}
      </div>
    );
  },
);

ImageInspect.displayName = 'ImageInspect';

export default ImageInspect;
