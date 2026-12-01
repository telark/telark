import React, { memo, useCallback, useState } from 'react';
import { App as AntdApp, Button, Checkbox, Dropdown, Tooltip } from 'antd';
import {
  CloseCircleOutlined,
  ClearOutlined,
  EditOutlined,
  EyeOutlined,
  MoreOutlined,
  SyncOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router-dom';
import {
  APP_ROUTES,
  CARD_ASIDE_STYLE,
  CARD_HEADER_STYLE,
  CARD_IDENTITY_STYLE,
  CARD_LAYOUT,
  CARD_TAG_ROW_STYLE,
  CARD_TEXTS,
  CARD_TITLE_COLUMN_STYLE,
  CARD_TITLE_STYLE,
  DEFAULT_COLORS,
  TRUNCATE_STYLE,
  getCardMenuButtonStyle,
  FONT_SIZE,
} from '../../../../../constants';
import type { Application, ApplicationProtection, SyncStatusValue } from '../../../models';
import { APPLICATIONS_UI, SYNC_STATUS_VALUE } from '../../../constants';
import { CardTagList } from '../../../../../components/display/card';
import ProtectionBadge from '../../protection/ProtectionBadge';
import ApplicationHealthIndicator from '../../display/ApplicationHealthIndicator';
import FancySpinner from '../../../../../components/animation/FancySpinner';
import TimeAgo from '../../../../../components/display/time/TimeAgo';
import { useDispatch, useSelector } from 'react-redux';
import type { AppDispatch, RootState } from '../../../../../store';
import { resetApplicationThunk } from '../../../store';
import { forceSyncApplication } from '../../../utils/management/sync';
import { syncBlockedTooltip } from '../../../utils/syncTooltip';
import ApplicationResetModal from '../../reset/ApplicationResetModal';
import {
  usePermission,
  ACTION_PERMISSIONS,
} from '../../../../auth/hooks/permissions/permissionEngine';

interface ApplicationCardHeaderProps {
  application: Application;
  onEditApplication: (application: Application) => void;
  bulkMode?: boolean;
  selected?: boolean;
  onToggleSelect?: (name: string, checked: boolean) => void;
  // null while the plans load; unset when the viewer can't read them.
  protection?: ApplicationProtection | null;
}

// A finished sync shows nothing: its status stays in the store, and a lasting check mark beside
// the protection badge read as a second badge.
const SYNC_TAG_CONFIG: Partial<Record<SyncStatusValue, { icon: React.ReactNode; label: string }>> =
  {
    syncing: {
      icon: <FancySpinner size={14} />,
      label: APPLICATIONS_UI.CARD.SYNC_STATUS.SYNCING,
    },
    failed: {
      icon: (
        <CloseCircleOutlined style={{ fontSize: FONT_SIZE.BASE, color: DEFAULT_COLORS.DANGER }} />
      ),
      label: APPLICATIONS_UI.CARD.SYNC_STATUS.FAILED,
    },
  };

const ApplicationCardHeader: React.FC<ApplicationCardHeaderProps> = memo(
  ({
    application,
    onEditApplication,
    bulkMode = false,
    selected = false,
    onToggleSelect,
    protection,
  }) => {
    const navigate = useNavigate();
    const dispatch: AppDispatch = useDispatch();
    const { message } = AntdApp.useApp();
    const syncingFlag = useSelector((s: RootState) =>
      Boolean(s.applications.syncing?.[application.name]),
    );
    const syncStatus = useSelector(
      (s: RootState) =>
        s.applications.syncStatus?.[application.name] as SyncStatusValue | undefined,
    );
    const isSyncing = syncingFlag || syncStatus === SYNC_STATUS_VALUE.SYNCING;
    const syncTag = syncStatus && SYNC_TAG_CONFIG[syncStatus];
    const syncCompletedAt = useSelector(
      (s: RootState) => s.applications.syncCompletedAt?.[application.name],
    );
    const syncLastError = useSelector(
      (s: RootState) => s.applications.syncLastError?.[application.name],
    );
    const [menuOpen, setMenuOpen] = useState(false);
    const [resetModalOpen, setResetModalOpen] = useState(false);
    const [resetLoading, setResetLoading] = useState(false);

    const canEdit = usePermission(
      ACTION_PERMISSIONS.applications.edit.scope,
      ACTION_PERMISSIONS.applications.edit.level,
      ACTION_PERMISSIONS.applications.edit.deny,
    );
    const canForceSync = usePermission(
      ACTION_PERMISSIONS.applications.forceSync.scope,
      ACTION_PERMISSIONS.applications.forceSync.level,
      ACTION_PERMISSIONS.applications.forceSync.deny,
    );
    const canReset = usePermission(
      ACTION_PERMISSIONS.applications.delete.scope,
      ACTION_PERMISSIONS.applications.delete.level,
      ACTION_PERMISSIONS.applications.delete.deny,
    );

    const detailsPath = APP_ROUTES.APPLICATION_DETAILS.replace(':name', application.name);

    const handleMenuClick = useCallback(
      (info: { key: string; domEvent: React.MouseEvent | React.KeyboardEvent }) => {
        info.domEvent.stopPropagation();
        if (
          isSyncing &&
          (info.key === 'edit' || info.key === 'reset' || info.key === 'forceSync')
        ) {
          return;
        }
        if (info.key === 'view') {
          navigate(detailsPath);
          return;
        }
        if (info.key === 'edit') {
          setMenuOpen(false);
          onEditApplication(application);
          return;
        }
        if (info.key === 'forceSync') {
          setMenuOpen(false);
          void forceSyncApplication(application.name).then((err) => {
            if (err) message.error(err);
          });
          return;
        }
        if (info.key === 'reset') {
          setMenuOpen(false);
          setResetModalOpen(true);
        }
      },
      [application, detailsPath, isSyncing, message, navigate, onEditApplication],
    );

    const handleConfirmReset = useCallback(async () => {
      setResetLoading(true);
      try {
        await dispatch(resetApplicationThunk(application.name)).unwrap();
        setResetModalOpen(false);
        navigate(APP_ROUTES.APPLICATIONS);
      } catch (err) {
        message.error(typeof err === 'string' ? err : APPLICATIONS_UI.CARD.ACTIONS.RESET_FAILED);
      } finally {
        setResetLoading(false);
      }
    }, [application.name, dispatch, message, navigate]);

    const descriptionText = String(application.description || '').trim();
    const labelWithTooltip = (text: string, tooltip: string | undefined) =>
      tooltip ? (
        <Tooltip title={tooltip}>
          <span>{text}</span>
        </Tooltip>
      ) : (
        text
      );
    const title = application.displayName || application.name;
    const namespaceNames = (application.namespaces?.items ?? []).map((item) => item.name);

    return (
      <>
        <div style={CARD_HEADER_STYLE}>
          <div style={CARD_IDENTITY_STYLE}>
            {bulkMode ? (
              <span
                role="none"
                style={{ display: 'inline-flex', alignItems: 'center' }}
                onClick={(e) => e.stopPropagation()}
              >
                <Checkbox
                  checked={selected}
                  onChange={(e) => onToggleSelect?.(application.name, e.target.checked)}
                />
              </span>
            ) : null}
            <span style={CARD_TITLE_COLUMN_STYLE}>
              <span title={title} style={CARD_TITLE_STYLE}>
                {title}
              </span>
              {descriptionText && (
                <span
                  title={descriptionText}
                  style={{
                    ...TRUNCATE_STYLE,
                    fontSize: CARD_LAYOUT.META_FONT_SIZE_PX,
                    color: DEFAULT_COLORS.TEXT_MUTED,
                  }}
                >
                  {descriptionText}
                </span>
              )}
              {namespaceNames.length > 0 && (
                <span style={CARD_TAG_ROW_STYLE}>
                  <CardTagList tags={namespaceNames} />
                </span>
              )}
            </span>
          </div>
          <div style={{ ...CARD_ASIDE_STYLE, marginTop: CARD_LAYOUT.CORNER_OFFSET_PX }}>
            {syncTag ? (
              <Tooltip
                title={
                  <>
                    {syncTag.label}
                    {!isSyncing && syncCompletedAt ? (
                      <>
                        {' · '}
                        <TimeAgo date={syncCompletedAt} />
                      </>
                    ) : null}
                    {syncStatus === 'failed' && syncLastError ? <div>{syncLastError}</div> : null}
                  </>
                }
              >
                <span
                  aria-label={syncTag.label}
                  style={{ display: 'inline-flex', alignItems: 'center' }}
                >
                  {syncTag.icon}
                </span>
              </Tooltip>
            ) : null}
            {protection && <ProtectionBadge protection={protection} />}
            <ApplicationHealthIndicator status={application.health?.status} />
            <Dropdown
              trigger={['click']}
              placement="bottomRight"
              open={menuOpen}
              onOpenChange={setMenuOpen}
              menu={{
                items: [
                  { key: 'view', label: APPLICATIONS_UI.CARD.ACTIONS.VIEW, icon: <EyeOutlined /> },
                  {
                    key: 'forceSync',
                    label: labelWithTooltip(
                      APPLICATIONS_UI.CARD.ACTIONS.FORCE_SYNC,
                      syncBlockedTooltip(
                        canForceSync,
                        APPLICATIONS_UI.CARD.ACTIONS.FORCE_SYNC_PERMISSION_DENIED_TOOLTIP,
                        isSyncing,
                      ),
                    ),
                    icon: <SyncOutlined />,
                    disabled: !canForceSync || isSyncing,
                  },
                  {
                    key: 'edit',
                    label: labelWithTooltip(
                      APPLICATIONS_UI.CARD.ACTIONS.EDIT,
                      syncBlockedTooltip(
                        canEdit,
                        APPLICATIONS_UI.CARD.ACTIONS.EDIT_PERMISSION_DENIED_TOOLTIP,
                        isSyncing,
                      ),
                    ),
                    icon: <EditOutlined />,
                    disabled: !canEdit || isSyncing,
                  },
                  { type: 'divider' as const },
                  {
                    key: 'reset',
                    label: labelWithTooltip(
                      APPLICATIONS_UI.CARD.ACTIONS.RESET,
                      syncBlockedTooltip(
                        canReset,
                        APPLICATIONS_UI.CARD.ACTIONS.RESET_PERMISSION_DENIED_TOOLTIP,
                        isSyncing,
                      ),
                    ),
                    icon: <ClearOutlined />,
                    danger: true,
                    disabled: !canReset || isSyncing,
                  },
                ],
                onClick: handleMenuClick,
              }}
            >
              <Button
                type="text"
                shape="circle"
                icon={<MoreOutlined rotate={90} />}
                aria-label={CARD_TEXTS.ACTIONS_LABEL(title)}
                onClick={(e) => {
                  e.stopPropagation();
                }}
                style={getCardMenuButtonStyle(menuOpen)}
              />
            </Dropdown>
          </div>
        </div>
        <ApplicationResetModal
          open={resetModalOpen}
          onClose={() => setResetModalOpen(false)}
          onConfirm={handleConfirmReset}
          applicationNames={[application.name]}
          loading={resetLoading}
        />
      </>
    );
  },
);

ApplicationCardHeader.displayName = 'ApplicationCardHeader';

export default ApplicationCardHeader;
