import React, { memo, useId, useMemo } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Empty, Typography } from 'antd';
import {
  APP_ROUTES,
  DEFAULT_COLORS,
  EMPTY_CLASS,
  FONT_SIZE,
  FONT_WEIGHT,
  HEADER_LAYOUT,
  Icons,
  LINE_HEIGHT,
  SHARED_DETAILS_CONSTANTS,
  SPACING,
} from '../../../constants';
import { LIST_PAGE } from '../../../constants/shared/pages';
import FullPageLoader from '../../../components/display/views/FullPageLoader';
import { DataViewError, PageContainer } from '../../../components/shared';
import { IMAGE_DETAIL_TEXTS as T, IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import { useImageRepository } from '../hooks/useImageRepository';
import VersionsTable from '../components/VersionsTable';
import ImageHistoryTable from '../components/ImageHistoryTable';

const ImagesIcon = Icons.Container;

const headingStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.LG,
  fontWeight: FONT_WEIGHT.SEMIBOLD,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
};

const noteStyle: React.CSSProperties = {
  margin: SPACING.NONE,
  fontSize: FONT_SIZE.MD,
  lineHeight: LINE_HEIGHT.BASE,
  color: DEFAULT_COLORS.TEXT_MUTED,
};

const Section: React.FC<{ title: string; note?: string; children: React.ReactNode }> = ({
  title,
  note,
  children,
}) => {
  const headingId = useId();
  return (
    <section
      aria-labelledby={headingId}
      style={{ display: 'flex', flexDirection: 'column', gap: SPACING.SM }}
    >
      <h2 id={headingId} style={headingStyle}>
        {title}
      </h2>
      {note ? <p style={noteStyle}>{note}</p> : null}
      {children}
    </section>
  );
};

const ImageDetailPage: React.FC = memo(() => {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const name = params.get(IMAGES_CONFIG.NAME_PARAM) ?? '';
  const { repository, notFound, error, refresh } = useImageRepository(name);

  const breadcrumbs = useMemo(
    () => [
      { label: IMAGES_TEXTS.TITLE, onClick: () => navigate(APP_ROUTES.IMAGES) },
      { label: name },
    ],
    [name, navigate],
  );

  if (error) {
    return (
      <div style={SHARED_DETAILS_CONSTANTS.STATES.ERROR_CONTAINER}>
        <DataViewError variant="fullPage" title={T.LOAD_FAILED} message={error} onRetry={refresh} />
      </div>
    );
  }
  if (notFound) {
    return (
      <PageContainer breadcrumbs={breadcrumbs} gap={LIST_PAGE.CONTENT_GAP_PX}>
        <Empty
          className={EMPTY_CLASS.PAGE}
          image={<ImagesIcon size={32} />}
          description={
            <>
              <Typography.Title level={2}>{T.NOT_FOUND.TITLE}</Typography.Title>
              <Typography.Text>{T.NOT_FOUND.DESCRIPTION}</Typography.Text>
            </>
          }
        />
      </PageContainer>
    );
  }
  // Until the repository is known: the route's spinner, in its place.
  if (!repository) return <FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT} />;

  return (
    <PageContainer breadcrumbs={breadcrumbs} subtitle={T.SUBTITLE} gap={LIST_PAGE.CONTENT_GAP_PX}>
      {/* The list pages' subheader slot, empty here, so the first section lands where their toolbar does. */}
      <div aria-hidden style={{ height: LIST_PAGE.SUBHEADER_ROW_HEIGHT_PX }} />
      <Section title={T.VERSIONS_TITLE} note={repository.orderKnown ? undefined : T.ORDER_UNKNOWN}>
        <VersionsTable versions={repository.versions} />
      </Section>
      <Section title={T.HISTORY_TITLE}>
        <ImageHistoryTable history={repository.history} />
      </Section>
    </PageContainer>
  );
});

ImageDetailPage.displayName = 'ImageDetailPage';

export default ImageDetailPage;
