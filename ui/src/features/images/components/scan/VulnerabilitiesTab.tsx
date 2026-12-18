import React, { memo, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  App as AntdApp,
  Button,
  Empty,
  Input,
  Segmented,
  Select,
  Switch,
  Tooltip,
  Typography,
} from 'antd';
import {
  SafetyCertificateOutlined,
  ScanOutlined,
  SearchOutlined,
  WarningOutlined,
} from '@ant-design/icons';
import {
  APP_ROUTES,
  DEFAULT_COLORS,
  EMPTY_CLASS,
  FONT_SIZE,
  MONOSPACE_CLASS,
  SPACING,
} from '../../../../constants';
import logger from '../../../../logging';
import { DateAndAge } from '../../../../components/display/details';
import ListLoader from '../../../../components/display/views/ListLoader';
import { DataViewError } from '../../../../components/shared';
import { pollWhileVisible } from '../../../../utils/helpers/poll';
import { usePermission } from '../../../auth/hooks/permissions/permissionEngine';
import { fetchImageRepository } from '../../clients/images';
import { fetchFindings, requestScan } from '../../clients/scan';
import { IMAGES_PERMISSIONS } from '../../constants/images';
import { SCAN_CONFIG, SCAN_TEXTS as T, SEVERITIES, SEVERITY_KEYS } from '../../constants/scan';
import { useKeyedRead } from '../../hooks/useKeyedRead';
import type { ImageRepository, ImageVersion } from '../../models/images';
import type { ScanFindingsPage, ScanSummary } from '../../models/scan';
import { versionLabel } from '../../utils/compare';
import { failureText, isoFromUnix } from '../../utils/images';
import { filterFindings, isScanned, reasonText, saferVersion } from '../../utils/scan';
import { controlsStyle, Field } from '../compare/CompareParts';
import FindingsTable from './FindingsTable';

const S = T.STATES;
const { SCAN } = IMAGES_PERMISSIONS;
const lineStyle: React.CSSProperties = {
  display: 'flex',
  flexWrap: 'wrap',
  alignItems: 'center',
  gap: SPACING.SM,
  fontSize: FONT_SIZE.MD,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
};

export const ScanEmpty: React.FC<{
  title: string;
  description: string;
  children?: React.ReactNode;
}> = ({ title, description, children }) => (
  <Empty
    className={EMPTY_CLASS.SECTION}
    image={false}
    description={
      <>
        <Typography.Title level={3}>{title}</Typography.Title>
        <Typography.Text>{description}</Typography.Text>
      </>
    }
  >
    {children}
  </Empty>
);

const stateCopy = (scan?: ScanSummary): { TITLE: string; DESCRIPTION: string } => {
  if (!scan) return S.PENDING;
  if (scan.state === 'failed') {
    return { TITLE: S.FAILED.TITLE, DESCRIPTION: T.FAILED_DESCRIPTION(reasonText(scan.reason)) };
  }
  return scan.state === 'skipped' ? S.SKIPPED : S.UNSUPPORTED;
};

const ScanLine: React.FC<{ scan: ScanSummary }> = ({ scan }) => (
  <div style={{ ...lineStyle, fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_MUTED }}>
    <span>
      {scan.os ? `${scan.os}, ${T.SCANNED_AT.toLowerCase()}` : T.SCANNED_AT}{' '}
      <DateAndAge date={isoFromUnix(scan.scannedAt)} />
      {scan.dbUpdatedAt ? (
        <>
          , {T.DB_AT.toLowerCase()} <DateAndAge date={isoFromUnix(scan.dbUpdatedAt)} />
        </>
      ) : null}
    </span>
  </div>
);

const Findings: React.FC<{ page: ScanFindingsPage }> = ({ page }) => {
  const [severity, setSeverity] = useState('');
  const [fixable, setFixable] = useState(false);
  const [search, setSearch] = useState('');
  const counts = page.summary.findings?.counts;
  const rows = useMemo(
    () => filterFindings(page.items, { severity, fixable, search }),
    [page, severity, fixable, search],
  );
  const options = [
    { value: '', label: `${T.ALL} ${page.total}` },
    ...SEVERITIES.filter((s) => (counts?.[SEVERITY_KEYS[s]] ?? 0) > 0).map((s) => ({
      value: s,
      label: `${T.SEVERITY[s]} ${counts?.[SEVERITY_KEYS[s]]}`,
    })),
  ];
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
      <div style={{ ...lineStyle, gap: SPACING.LG }}>
        <Segmented value={severity} onChange={setSeverity} options={options} />
        <label style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.SM }}>
          <Switch size="small" checked={fixable} onChange={setFixable} />
          {T.FIXABLE_ONLY}
        </label>
        <div style={{ marginLeft: 'auto' }}>
          <Input
            allowClear
            prefix={<SearchOutlined />}
            aria-label={T.SEARCH}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={T.SEARCH}
            style={{ width: SCAN_CONFIG.SEARCH_MIN_PX }}
          />
        </div>
      </div>
      <FindingsTable
        key={`${severity}:${fixable}:${search}`}
        items={rows}
        pageSize={SCAN_CONFIG.FINDINGS_PAGE_SIZE}
        empty={T.NO_MATCH}
        firstScannedAt={page.summary.firstScannedAt}
      />
    </div>
  );
};

const ScannedBody: React.FC<{ repository: string; version: ImageVersion }> = ({
  repository,
  version,
}) => {
  const query = new URLSearchParams({ name: repository, digest: version.digest }).toString();
  const { data, error, refresh } = useKeyedRead(query, fetchFindings, T.TAB);
  if (error) {
    return <DataViewError variant="table" title={T.TAB} message={error} onRetry={refresh} />;
  }
  return data ? <Findings page={data} /> : <ListLoader />;
};

const VersionBody: React.FC<{
  repository: ImageRepository;
  version: ImageVersion;
  onCompare: (digests: string[]) => void;
}> = ({ repository, version, onCompare }) => {
  const { scan } = version;
  if (!isScanned(scan)) {
    const copy = stateCopy(scan);
    return <ScanEmpty title={copy.TITLE} description={copy.DESCRIPTION} />;
  }
  const safer = saferVersion(repository.versions, version);
  return (
    <>
      <ScanLine scan={scan} />
      {scan.osEndOfLife ? (
        <div style={lineStyle}>
          <WarningOutlined aria-hidden style={{ color: DEFAULT_COLORS.WARNING_TEXT }} />
          {T.OS_END_OF_LIFE(scan.os ?? '')}
        </div>
      ) : null}
      {safer ? (
        <div style={lineStyle}>
          <SafetyCertificateOutlined aria-hidden style={{ color: DEFAULT_COLORS.SUCCESS_TEXT }} />
          <span>
            <span className={MONOSPACE_CLASS}>{versionLabel(safer.version)}</span>
            {T.SAFER(safer.fewer)}
          </span>
          <Button size="small" onClick={() => onCompare([version.digest, safer.version.digest])}>
            {T.COMPARE_WITH}
          </Button>
        </div>
      ) : null}
      {scan.findings.total === 0 ? (
        <ScanEmpty title={S.CLEAN.TITLE} description={S.CLEAN.DESCRIPTION} />
      ) : (
        <ScannedBody
          key={`${version.digest}:${scan.scannedAt}`}
          repository={repository.repository}
          version={version}
        />
      )}
    </>
  );
};

interface ScanRequest {
  digest: string;
  scannedAt: number;
}

const scannedAtOf = (version?: ImageVersion): number => version?.scan?.scannedAt ?? 0;
const isWaiting = (request: ScanRequest, versions: ImageVersion[]): boolean =>
  scannedAtOf(versions.find((v) => v.digest === request.digest)) === request.scannedAt;

// One version's known vulnerabilities, the newest running version first.
const VulnerabilitiesTab: React.FC<{
  repository: ImageRepository;
  onCompare: (digests: string[]) => void;
  onRefresh: () => void;
}> = memo(({ repository, onCompare, onRefresh }) => {
  const navigate = useNavigate();
  const { message } = AntdApp.useApp();
  const { versions, scanning } = repository;
  const [digest, setDigest] = useState((versions.find((v) => v.running) ?? versions[0])?.digest);
  const [requested, setRequested] = useState<ScanRequest | null>(null);
  const canScan = usePermission(SCAN.scope, SCAN.level);
  const name = repository.repository;
  const version = versions.find((v) => v.digest === digest);
  // Running until the version carries a newer scan than the one the request was made on.
  const waiting = requested && isWaiting(requested, versions) ? requested : null;
  useEffect(() => {
    if (!waiting) return;
    return pollWhileVisible(() => {
      fetchImageRepository(name).then(
        (next) => {
          if (!isWaiting(waiting, next.versions)) onRefresh();
        },
        (error: unknown) => logger.debug(T.TAB, error),
      );
    }, SCAN_CONFIG.SCAN_POLL_MS);
  }, [waiting, name, onRefresh]);

  if (!scanning?.available) {
    return (
      <ScanEmpty title={S.ABSENT.TITLE} description={S.ABSENT.DESCRIPTION}>
        <Button
          style={{ marginTop: SPACING.MD }}
          onClick={() => navigate(`${APP_ROUTES.SETTINGS}/inventory`)}
        >
          {T.OPEN_SETTINGS}
        </Button>
      </ScanEmpty>
    );
  }
  if (!scanning.enabled) {
    return (
      <ScanEmpty title={S.PAUSED.TITLE} description={S.PAUSED.DESCRIPTION}>
        <Button
          style={{ marginTop: SPACING.MD }}
          onClick={() => navigate(`${APP_ROUTES.SETTINGS}/inventory`)}
        >
          {T.OPEN_SETTINGS}
        </Button>
      </ScanEmpty>
    );
  }
  if (!version) return null;

  const scanNow = () => {
    setRequested({ digest: version.digest, scannedAt: scannedAtOf(version) });
    requestScan(name, version.digest)
      .then(() => message.success(T.SCAN_REQUESTED))
      .catch((error: unknown) => {
        setRequested(null);
        message.error(failureText(error, T.SCAN_REQUEST_FAILED));
      });
  };
  const inProgress = waiting?.digest === version.digest;
  const scannable = !['skipped', 'unsupported'].includes(version.scan?.state ?? '');
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
      <div style={controlsStyle}>
        <Field label={T.VERSION}>
          <Select
            aria-label={T.VERSION}
            value={version.digest}
            style={{ width: SCAN_CONFIG.VERSION_SELECT_PX }}
            options={versions.map((v) => ({ value: v.digest, label: versionLabel(v) }))}
            onChange={setDigest}
          />
        </Field>
        {scannable ? (
          <Tooltip title={canScan ? undefined : T.SCAN_DENIED}>
            <Button
              icon={<ScanOutlined />}
              loading={inProgress}
              disabled={!canScan}
              onClick={scanNow}
              style={{ marginLeft: 'auto' }}
            >
              {inProgress ? T.SCANNING : T.SCAN_NOW}
            </Button>
          </Tooltip>
        ) : null}
      </div>
      <VersionBody repository={repository} version={version} onCompare={onCompare} />
    </div>
  );
});

VulnerabilitiesTab.displayName = 'VulnerabilitiesTab';

export default VulnerabilitiesTab;
