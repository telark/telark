import React, { memo } from 'react';
import { App as AntdApp, Button } from 'antd';
import { CopyOutlined, ExportOutlined } from '@ant-design/icons';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  Icons,
  LINE_HEIGHT,
  MONOSPACE_CLASS,
  RADIUS,
  SPACING,
  TRUNCATE_STYLE,
} from '../../../../constants';
import { DateAndAge } from '../../../../components/display/details';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG } from '../../constants/images';
import type { ImageRepository } from '../../models/images';
import {
  behindOf,
  copyWithToast,
  distinctSorted,
  formatSize,
  isoFromUnix,
  newestBuilt,
  oldestDays,
  platformOf,
  pullSecretsOf,
  splitRepository,
} from '../../utils/images';
import HealthChip from '../HealthChip';
import { ApplicationPills } from '../ImagesTable';
import { PullSecretLine } from '../RepositoryParts';

const ImagesIcon = Icons.Container;
const F = T.FACTS;
// Off scale, kept exact: the identity chip is two control heights square.
const CHIP_PX = 44;
// A commit SHA cut for display, the full one on hover.
const REVISION_CHARS = 12;

const chipStyle: React.CSSProperties = {
  width: CHIP_PX,
  height: CHIP_PX,
  flexShrink: 0,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  borderRadius: RADIUS.LG,
  border: `1px solid ${DEFAULT_COLORS.BORDER_DEFAULT}`,
  background: DEFAULT_COLORS.SURFACE_ELEVATED,
  color: DEFAULT_COLORS.TEXT_SECONDARY,
};

const titleStyle: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.XXL,
  fontWeight: FONT_WEIGHT.SEMIBOLD,
  lineHeight: LINE_HEIGHT.TIGHT,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
};

const sublineStyle: React.CSSProperties = {
  ...TRUNCATE_STYLE,
  display: 'flex',
  alignItems: 'center',
  gap: SPACING.MD,
  fontSize: FONT_SIZE.SM,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const factStyle = (first: boolean): React.CSSProperties => ({
  minWidth: 0,
  display: 'flex',
  flexDirection: 'column',
  gap: SPACING.XXS,
  ...(first
    ? {}
    : { borderLeft: `1px solid ${DEFAULT_COLORS.BORDER_DEFAULT}`, paddingLeft: SPACING.XL }),
});

interface Fact {
  label: string;
  value: React.ReactNode;
}

const sourceLink = (source: string) => (
  <a href={source} target="_blank" rel="noopener noreferrer" style={TRUNCATE_STYLE} title={source}>
    {source.replace(/^https:\/\//, '')}
  </a>
);

// How long the oldest running version has run, and how many newer versions it trails.
const oldestRunning = (repository: ImageRepository): Fact | null => {
  const days = oldestDays(repository);
  if (days === undefined) return null;
  const behind = behindOf(repository) ?? 0;
  return {
    label: F.OLDEST_RUNNING,
    value: (
      <>
        {T.AGE(days)}
        {behind > 0 ? (
          <>
            {', '}
            <span style={{ color: DEFAULT_COLORS.WARNING_TEXT }}>{T.BEHIND(behind)}</span>
          </>
        ) : null}
      </>
    ),
  };
};

// The facts the registry read of the newest dated version, then who runs it; one it didn't read
// is left out.
const factsOf = (repository: ImageRepository): Fact[] => {
  const registry = newestBuilt(repository.versions)?.registry;
  const apps = repository.applications ?? [];
  const platforms = distinctSorted(repository.versions.map(platformOf)).join(', ');
  const facts: (Fact | null)[] = [
    registry?.created
      ? { label: F.NEWEST_BUILD, value: <DateAndAge date={isoFromUnix(registry.created)} /> }
      : null,
    registry?.sizeBytes ? { label: F.SIZE, value: formatSize(registry.sizeBytes) } : null,
    platforms ? { label: F.PLATFORMS, value: platforms } : null,
    registry?.source ? { label: F.SOURCE, value: sourceLink(registry.source) } : null,
    registry?.revision
      ? {
          label: F.REVISION,
          value: (
            <span className={MONOSPACE_CLASS} title={registry.revision}>
              {registry.revision.slice(0, REVISION_CHARS)}
            </span>
          ),
        }
      : null,
    apps.length > 0
      ? {
          label: F.APPLICATIONS,
          value: (
            <ApplicationPills
              apps={apps}
              total={repository.applicationsTotal}
              max={IMAGES_CONFIG.MAX_LIST_APPS}
            />
          ),
        }
      : null,
    registry?.authors
      ? {
          label: F.AUTHORS,
          value: (
            <span style={TRUNCATE_STYLE} title={registry.authors}>
              {registry.authors}
            </span>
          ),
        }
      : null,
    oldestRunning(repository),
  ];
  return facts.filter((fact): fact is Fact => fact !== null);
};

// The Package page header: who the image is, where it lives, and what the registry says of it.
const ImageFacts: React.FC<{ repository: ImageRepository }> = memo(({ repository }) => {
  const { message } = AntdApp.useApp();
  const { path } = splitRepository(repository.repository);
  const facts = factsOf(repository);
  const copyReference = () =>
    copyWithToast(message, repository.repository, T.REFERENCE_COPIED, T.REFERENCE_COPY_FAILED);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XXL }}>
      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: SPACING.LG }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: SPACING.MD,
            flex: '1 1 0',
            minWidth: 0,
          }}
        >
          <span aria-hidden style={chipStyle}>
            <ImagesIcon size={FONT_SIZE.XXL} />
          </span>
          <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.XS, minWidth: 0 }}>
            <span style={{ display: 'flex', alignItems: 'center', gap: SPACING.SM, minWidth: 0 }}>
              <h2 style={titleStyle} title={repository.repository}>
                {path}
              </h2>
              <HealthChip health={repository.health} />
            </span>
            <span style={sublineStyle}>
              <span className={MONOSPACE_CLASS} style={TRUNCATE_STYLE}>
                {repository.repository}
              </span>
              <PullSecretLine secrets={pullSecretsOf(repository.pulls)} />
            </span>
          </div>
        </div>
        <div style={{ display: 'flex', gap: SPACING.SM, flexShrink: 0 }}>
          <Button icon={<CopyOutlined />} onClick={copyReference}>
            {T.COPY_REFERENCE}
          </Button>
          <Button
            icon={<ExportOutlined />}
            href={repository.registryUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            {T.OPEN_REGISTRY}
          </Button>
        </div>
      </div>
      {facts.length > 0 ? (
        <dl
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            rowGap: SPACING.MD,
            columnGap: SPACING.XL,
            margin: SPACING.NONE,
          }}
        >
          {facts.map((fact, index) => (
            <div key={fact.label} style={factStyle(index === 0)}>
              <dt style={{ fontSize: FONT_SIZE.SM, color: DEFAULT_COLORS.TEXT_MUTED }}>
                {fact.label}
              </dt>
              <dd style={{ margin: SPACING.NONE, color: DEFAULT_COLORS.TEXT_PRIMARY }}>
                {fact.value}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
    </div>
  );
});

ImageFacts.displayName = 'ImageFacts';

export default ImageFacts;
