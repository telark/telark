import React from 'react';
import { Empty, Select, Typography } from 'antd';
import {
  DEFAULT_COLORS,
  EMPTY_CLASS,
  FONT_SIZE,
  LINE_HEIGHT,
  SPACING,
} from '../../../../constants';
import ListLoader from '../../../../components/display/views/ListLoader';
import { DataViewError } from '../../../../components/shared';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import type { ImageComparison } from '../../models/compare';
import { chosenWorkload, workloadOptions } from '../../utils/compare';

const noteStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.SM,
  lineHeight: LINE_HEIGHT.BASE,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

export const controlsStyle: React.CSSProperties = {
  display: 'flex',
  gap: SPACING.LG,
  flexWrap: 'wrap',
  alignItems: 'flex-end',
};

export const SectionEmpty: React.FC<{ title: string; description: string }> = ({
  title,
  description,
}) => (
  <Empty
    className={EMPTY_CLASS.SECTION}
    image={false}
    description={
      <>
        <Typography.Title level={3}>{title}</Typography.Title>
        <Typography.Text>{description}</Typography.Text>
      </>
    }
  />
);

export const Field: React.FC<{ label: string; children: React.ReactNode }> = ({
  label,
  children,
}) => (
  <div
    style={{
      display: 'flex',
      flexDirection: 'column',
      gap: SPACING.XS,
      minWidth: CC.CONTROL_MIN_PX,
    }}
  >
    <span style={noteStyle}>{label}</span>
    {children}
  </div>
);

// Shown only when more than one workload could be read.
export const WorkloadField: React.FC<{
  data: ImageComparison | null;
  chosen: string;
  onChange: (workload: string) => void;
}> = ({ data, chosen, onChange }) => {
  const candidates = data?.candidates ?? [];
  if (candidates.length < 2) return null;
  return (
    <Field label={CT.WORKLOAD}>
      <Select
        aria-label={CT.WORKLOAD}
        value={chosenWorkload(chosen, data)}
        options={workloadOptions(candidates)}
        onChange={onChange}
      />
    </Field>
  );
};

// What the last sample missed, said once above the result.
export const Notes: React.FC<{ data: ImageComparison }> = ({ data }) => {
  const notes = [
    ...(data.metricsAvailable ? [] : [CT.NOTES.METRICS]),
    ...(data.kubeletAvailable ? [] : [CT.NOTES.KUBELET]),
    ...(data.capped ? [CT.NOTES.CAPPED] : []),
  ];
  return (
    <>
      {notes.map((note) => (
        <p key={note} style={noteStyle}>
          {note}
        </p>
      ))}
    </>
  );
};

export interface UsageResultProps {
  data: ImageComparison | null;
  notFound: boolean;
  error: string | null;
  refresh: () => void;
  texts: { loadFailed: string; off: string; noData: { TITLE: string; DESCRIPTION: string } };
  hasData: (data: ImageComparison) => boolean;
  renderBody: (data: ImageComparison) => React.ReactNode;
}

// Sampling off goes before no data: discovery answers it with an empty read.
export const UsageResult: React.FC<UsageResultProps> = ({
  data,
  notFound,
  error,
  refresh,
  texts,
  hasData,
  renderBody,
}) => {
  if (error) {
    return (
      <DataViewError variant="table" title={texts.loadFailed} message={error} onRetry={refresh} />
    );
  }
  if (data?.enabled === false) return <SectionEmpty title={CT.OFF.TITLE} description={texts.off} />;
  if (notFound || (data && !hasData(data))) {
    return <SectionEmpty title={texts.noData.TITLE} description={texts.noData.DESCRIPTION} />;
  }
  if (!data) {
    return <ListLoader />;
  }
  return renderBody(data);
};
