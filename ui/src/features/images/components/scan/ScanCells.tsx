import React from 'react';
import { Tag } from 'antd';
import { CloseCircleFilled } from '@ant-design/icons';
import {
  CARD_TAG_ROW_STYLE,
  DEFAULT_COLORS,
  FONT_SIZE,
  SPACING,
  TAG_CLASS,
  TRUNCATE_STYLE,
  getPillColor,
} from '../../../../constants';
import { SCAN_TEXTS as T, SEVERITY_ACCENTS, SEVERITY_KEYS } from '../../constants/scan';
import type { ScanRollup, ScanSummary, ScanTotals, Severity } from '../../models/scan';
import { capitalized, isScanned, reasonText, sumCounts } from '../../utils/scan';

const stackStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  alignItems: 'flex-start',
  gap: SPACING.XXS,
  minWidth: 0,
};
const mutedLine: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  maxWidth: '100%',
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
};
const failedLine: React.CSSProperties = {
  display: 'inline-flex',
  alignItems: 'center',
  gap: SPACING.XS,
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
};

export const SeverityPill: React.FC<{ severity: Severity; count?: number }> = ({
  severity,
  count,
}) => (
  <Tag
    className={TAG_CLASS.AS_IS}
    color={SEVERITY_ACCENTS[severity] ? getPillColor(SEVERITY_ACCENTS[severity]) : undefined}
    style={{ fontVariantNumeric: 'tabular-nums' }}
  >
    {count === undefined ? T.SEVERITY[severity] : T.COUNT(count, T.SEVERITY[severity])}
  </Tag>
);

// The two most severe levels that have findings, then every finding and how many have a fix.
const pillsOf = (totals: ScanTotals): Severity[] =>
  (['CRITICAL', 'HIGH', 'MEDIUM', 'LOW', 'UNKNOWN'] as const)
    .filter((s) => totals.counts[SEVERITY_KEYS[s]] > 0)
    .slice(0, 2);

export const TotalsCell: React.FC<{ totals: ScanTotals; note?: string }> = ({ totals, note }) => {
  if (totals.total === 0) {
    return (
      <span style={stackStyle}>
        <span style={{ color: DEFAULT_COLORS.TEXT_SECONDARY }}>{T.NONE}</span>
        {note ? <span style={mutedLine}>{note}</span> : null}
      </span>
    );
  }
  const line = T.TOTAL(totals.total, sumCounts(totals.fixable));
  return (
    <span style={stackStyle}>
      <span style={{ ...CARD_TAG_ROW_STYLE, alignItems: 'center', flexWrap: 'nowrap' }}>
        {pillsOf(totals).map((s) => (
          <SeverityPill key={s} severity={s} count={totals.counts[SEVERITY_KEYS[s]]} />
        ))}
      </span>
      <span style={mutedLine} title={line}>
        {note ?? line}
      </span>
    </span>
  );
};

const Failed: React.FC<{ reason?: string }> = ({ reason }) => (
  <span style={stackStyle}>
    <span style={failedLine}>
      <CloseCircleFilled aria-hidden style={{ color: DEFAULT_COLORS.DANGER }} />
      {T.FAILED}
    </span>
    {reason ? (
      <span style={mutedLine} title={reasonText(reason)}>
        {capitalized(reasonText(reason))}
      </span>
    ) : null}
  </span>
);

// One version: its findings, or why there are none to show. Never a zero for an unscanned one.
export const ScanCell: React.FC<{ scan?: ScanSummary }> = ({ scan }) => {
  if (!scan) return <span style={mutedLine}>{T.PENDING}</span>;
  if (isScanned(scan)) return <TotalsCell totals={scan.findings} />;
  if (scan.state === 'failed') return <Failed reason={scan.reason} />;
  return <span style={mutedLine}>{scan.state === 'skipped' ? T.SKIPPED : T.UNSUPPORTED}</span>;
};

// One repository: its worst scanned version, and how many versions that covers when not all.
export const RollupCell: React.FC<{ rollup?: ScanRollup }> = ({ rollup }) => {
  if (!rollup) return <span style={mutedLine}>{T.PENDING}</span>;
  const { scanned, pending, failed, unsupported, skipped, worst } = rollup;
  if (worst) {
    const all = scanned + pending + failed + unsupported + skipped;
    return <TotalsCell totals={worst} note={scanned < all ? T.PARTIAL(scanned, all) : undefined} />;
  }
  if (failed > 0) return <Failed />;
  if (pending > 0) return <span style={mutedLine}>{T.PENDING}</span>;
  if (unsupported > 0) return <span style={mutedLine}>{T.UNSUPPORTED}</span>;
  return <span style={mutedLine}>{skipped > 0 ? T.SKIPPED : T.PENDING}</span>;
};
