import React from 'react';
import { BarsOutlined, LayoutOutlined } from '@ant-design/icons';
import { Empty, Segmented, Select, Tabs, Tooltip, Typography } from 'antd';
import {
  DEFAULT_COLORS,
  EMPTY_CLASS,
  FONT_SIZE,
  LINE_HEIGHT,
  SPACING,
  VIEW_SWITCH_CLASS,
} from '../../../../constants';
import ListLoader from '../../../../components/display/views/ListLoader';
import { DataViewError } from '../../../../components/shared';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import type { ImageComparison, SectionsView } from '../../models/compare';
import { chosenWorkload, COMPARE_GROUPS, workloadOptions } from '../../utils/compare';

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

export const stackStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  gap: SPACING.XL,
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

const VIEW_OPTIONS = [
  { value: 'flat' as const, Icon: BarsOutlined },
  { value: 'tabs' as const, Icon: LayoutOutlined },
].map(({ value, Icon }) => ({
  value,
  icon: (
    <Tooltip title={CT.VIEWS[value]}>
      <Icon aria-label={CT.VIEWS[value]} />
    </Tooltip>
  ),
}));

export const DisplaySwitch: React.FC<{
  view: SectionsView;
  onChange: (view: SectionsView) => void;
}> = ({ view, onChange }) => (
  <Segmented<SectionsView>
    className={VIEW_SWITCH_CLASS}
    aria-label={CT.DISPLAY}
    value={view}
    onChange={onChange}
    options={VIEW_OPTIONS}
    style={{ marginLeft: 'auto' }}
  />
);

// One tab per usage group, after the security tab when there is one.
export const SectionTabs: React.FC<{
  security?: React.ReactNode;
  renderUsage: (group: string) => React.ReactNode;
}> = ({ security, renderUsage }) => (
  <Tabs
    size="small"
    items={[
      ...(security ? [{ key: CC.SECURITY_TAB, label: CT.SECURITY, children: security }] : []),
      ...COMPARE_GROUPS.map(({ key, label }) => ({
        key,
        label,
        children: <div style={stackStyle}>{renderUsage(key)}</div>,
      })),
    ]}
  />
);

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
