import React, { memo, useState } from 'react';
import { Segmented, Tag } from 'antd';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  SPACING,
  TAG_CLASS,
  getPillColor,
} from '../../../../constants';
import ListLoader from '../../../../components/display/views/ListLoader';
import { DataViewError } from '../../../../components/shared';
import { fetchScanDiff } from '../../clients/scan';
import { SCAN_CONFIG, SCAN_TEXTS as T } from '../../constants/scan';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ImageVersion } from '../../models/images';
import type { ScanDiff, ScanTotals } from '../../models/scan';
import { isScanned, securityGroup, securityVerdict } from '../../utils/scan';
import { MirrorRows } from '../compare/CompareMirror';
import FindingsTable from './FindingsTable';

const C = T.COMPARE;
type Group = 'introduced' | 'resolved' | 'unchanged';
const GROUPS: { value: Group; label: string }[] = [
  { value: 'introduced', label: C.INTRODUCED },
  { value: 'resolved', label: C.RESOLVED },
  { value: 'unchanged', label: C.UNCHANGED },
];

const accentOf = (better?: boolean) => {
  if (better === undefined) return undefined;
  return better ? DEFAULT_COLORS.SUCCESS : DEFAULT_COLORS.WARNING;
};

const Changes: React.FC<{ diff: ScanDiff }> = ({ diff }) => {
  const [group, setGroup] = useState<Group>('introduced');
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
      <div>
        <Segmented<Group>
          value={group}
          onChange={setGroup}
          options={GROUPS.map((g) => ({
            value: g.value,
            label: `${g.label} ${diff[g.value].total}`,
          }))}
        />
      </div>
      <FindingsTable
        key={group}
        items={diff[group].items}
        pageSize={SCAN_CONFIG.DIFF_PAGE_SIZE}
        empty={C.EMPTY}
      />
      {diff[group].items.length < diff[group].total ? (
        <span style={{ fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_MUTED }}>
          {C.CUT(diff[group].items.length, diff[group].total)}
        </span>
      ) : null}
    </div>
  );
};

export const compareTitleStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.LG,
  fontWeight: FONT_WEIGHT.SEMIBOLD,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
};

const Diff: React.FC<{ query: string; before: ScanTotals; after: ScanTotals }> = ({
  query,
  before,
  after,
}) => {
  const { data, error, refresh } = useKeyedRead(query, fetchScanDiff, C.TITLE);
  if (error) {
    return <DataViewError variant="table" title={C.TITLE} message={error} onRetry={refresh} />;
  }
  if (!data) return <ListLoader />;
  const verdict = securityVerdict(data);
  return (
    <>
      <div style={{ display: 'flex', gap: SPACING.MD, alignItems: 'center' }}>
        <Tag className={TAG_CLASS.MEDIUM} color={getPillColor(accentOf(verdict.better))}>
          {verdict.pill}
        </Tag>
        <span style={{ fontSize: FONT_SIZE.BASE, color: DEFAULT_COLORS.TEXT_PRIMARY }}>
          {C.SENTENCE(data.introduced.total, data.resolved.total, data.unchanged.total)}
        </span>
      </div>
      <MirrorRows group={securityGroup(before, after)} />
      <Changes diff={data} />
    </>
  );
};

// What the after version changes in known vulnerabilities, whether or not the usage was sampled.
// Discovery refuses a diff of a version without a scan, so it is asked only for two scanned ones.
interface CompareSecurityProps {
  repository: string;
  a: ImageVersion;
  b: ImageVersion;
  // False inside a tab, which names the section.
  titled?: boolean;
}

const CompareSecurity: React.FC<CompareSecurityProps> = memo(
  ({ repository, a, b, titled = true }) => (
    <section
      aria-label={C.TITLE}
      style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}
    >
      {titled && <h3 style={compareTitleStyle}>{C.TITLE}</h3>}
      {isScanned(a.scan) && isScanned(b.scan) ? (
        <Diff
          query={new URLSearchParams({ name: repository, a: a.digest, b: b.digest }).toString()}
          before={a.scan.findings}
          after={b.scan.findings}
        />
      ) : (
        <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{C.NO_SCAN}</span>
      )}
    </section>
  ),
);

CompareSecurity.displayName = 'CompareSecurity';

export default CompareSecurity;
