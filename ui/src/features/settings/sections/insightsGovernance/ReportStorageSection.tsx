import React, { memo, useEffect, useState } from 'react';
import { useSelector } from 'react-redux';
import { App as AntdApp } from 'antd';
import SettingsCard from '../../components/SettingsCard';
import {
  SettingsDetails,
  SettingsField,
  SettingsHint,
  SettingsStack,
} from '../../components/SettingsFields';
import SnapshotStorageBar from '../../../applications/components/snapshots/SnapshotStorageBar';
import { volumePercentUsed } from '../../../applications/components/snapshots/snapshotStorageUtils';
import type { SnapshotStorageMetric } from '../../../applications/models';
import { fetchReportStorage } from '../../../plans/protection/clients';
import type { ReportStorageInfos } from '../../../plans/protection/models';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';
import {
  ACTION_PERMISSIONS,
  usePermission,
} from '../../../auth/hooks/permissions/permissionEngine';
import { selectProtectionPlansEnabled } from '../../../auth/store/slices/authConfigSlice';

const VIEW_REPORTS_PERMISSION = ACTION_PERMISSIONS.protectionPlans.viewReports;

const metricLine = (metric: SnapshotStorageMetric) =>
  `${metric.mb.toFixed(2)} MB (${metric.percent?.toFixed(2) ?? '0.00'}%)`;

// Read-only: reports are capped per plan, so the volume has no setting of its own.
const ReportStorageSection: React.FC = memo(() => {
  const plansEnabled = useSelector(selectProtectionPlansEnabled);
  const mayViewReportStorage = usePermission(
    VIEW_REPORTS_PERMISSION.scope,
    VIEW_REPORTS_PERMISSION.level,
    VIEW_REPORTS_PERMISSION.deny,
  );
  const canViewReportStorage = plansEnabled && mayViewReportStorage;
  const { message } = AntdApp.useApp();
  const [infos, setInfos] = useState<ReportStorageInfos | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!canViewReportStorage) return;
    // A cleaned-up run (a dev double mount, a page left) sets nothing and shows no toast.
    let canceled = false;
    setLoading(true);
    fetchReportStorage()
      .then(
        (next) => {
          if (!canceled) setInfos(next);
        },
        () => {
          if (canceled) return;
          setInfos(null);
          message.error(C.MESSAGES.REPORT_STORAGE_LOAD_FAILED);
        },
      )
      .finally(() => {
        if (!canceled) setLoading(false);
      });
    return () => {
      canceled = true;
    };
  }, [canViewReportStorage, message]);

  const renderContent = () => {
    if (!canViewReportStorage) {
      return <SettingsHint>{C.LABELS.REPORT_STORAGE_NO_ACCESS}</SettingsHint>;
    }
    if (loading) return <SettingsHint>{C.LABELS.REPORT_STORAGE_LOADING}</SettingsHint>;
    if (!infos) return null;
    return (
      <>
        <SettingsField label={C.LABELS.SNAPSHOT_STORAGE_USAGE_LABEL}>
          <SnapshotStorageBar
            percentUsed={infos.consumedSpace.percent ?? 0}
            volumePercentUsed={volumePercentUsed(infos)}
            metricsLine={`${infos.consumedSpace.mb.toFixed(2)} MB / ${infos.totalPVCSpace.mb.toFixed(2)} MB`}
          />
        </SettingsField>
        <SettingsDetails
          items={[
            {
              label: C.LABELS.SNAPSHOT_STORAGE_CONSUMED,
              value: metricLine(infos.consumedSpace),
            },
            {
              label: C.LABELS.SNAPSHOT_STORAGE_AVAILABLE,
              value: metricLine(infos.availableSpace),
            },
            { label: C.LABELS.REPORT_STORAGE_TOTAL_REPORTS, value: infos.totalReports },
          ]}
        />
      </>
    );
  };

  if (!plansEnabled) return null;

  return (
    <SettingsCard
      title={C.LABELS.REPORT_STORAGE_TITLE}
      description={C.LABELS.REPORT_STORAGE_DESCRIPTION}
    >
      <SettingsStack>{renderContent()}</SettingsStack>
    </SettingsCard>
  );
});

ReportStorageSection.displayName = 'ReportStorageSection';

export default ReportStorageSection;
