import React from 'react';
import { Empty, Typography } from 'antd';
import { Link } from 'react-router-dom';
import { PageContainer } from '../../../components/shared';
import { DEFAULT_COLORS, EMPTY_CLASS, Icons } from '../../../constants';
import { CLUSTER_INSIGHTS } from '../constants/insights';
import { INSIGHTS_UI } from '../constants/texts';

const P = INSIGHTS_UI.PAGE;

// Without the analyzer no list can load, so the page points to the settings that install it.
const InsightsNotInstalled: React.FC = () => (
  <PageContainer title={P.TITLE} subtitle={P.SUBTITLE}>
    <Empty
      className={EMPTY_CLASS.PAGE}
      image={<Icons.Insights size={32} />}
      description={
        <>
          <Typography.Title level={2}>{P.ANALYZER_NOT_INSTALLED_TITLE}</Typography.Title>
          <Typography.Text>{P.ANALYZER_NOT_INSTALLED}</Typography.Text>
        </>
      }
    >
      <Link
        to={CLUSTER_INSIGHTS.ANALYZER_SETTINGS_ROUTE}
        style={{ color: DEFAULT_COLORS.SUCCESS_TEXT }}
      >
        {P.OPEN_SETTINGS}
      </Link>
    </Empty>
  </PageContainer>
);

export default InsightsNotInstalled;
