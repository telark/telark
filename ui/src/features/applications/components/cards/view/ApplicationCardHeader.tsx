import React, { memo, useCallback, useState } from 'react';
import { App as AntdApp, Button, Checkbox, Dropdown, Tooltip } from 'antd';
import { ClearOutlined, EditOutlined, EyeOutlined, MoreOutlined } from '@ant-design/icons';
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
} from '../../../../../constants';
import type { Application, ApplicationProtection } from '../../../models';
import { APPLICATIONS_UI } from '../../../constants';
import { CardTagList } from '../../../../../components/display/card';
import ProtectionBadge from '../../protection/ProtectionBadge';
import ApplicationHealthIndicator from '../../display/ApplicationHealthIndicator';
import { useDispatch } from 'react-redux';
import type { AppDispatch } from '../../../../../store';
import { resetApplicationThunk } from '../../../store';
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
    const [menuOpen, setMenuOpen] = useState(false);
    const [resetModalOpen, setResetModalOpen] = useState(false);
    const [resetLoading, setResetLoading] = useState(false);

    const canEdit = usePermission(
      ACTION_PERMISSIONS.applications.edit.scope,
      ACTION_PERMISSIONS.applications.edit.level,
      ACTION_PERMISSIONS.applications.edit.deny,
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
        if (info.key === 'view') {
          navigate(detailsPath);
          return;
        }
        if (info.key === 'edit') {
          setMenuOpen(false);
          onEditApplication(application);
          return;
        }
        if (info.key === 'reset') {
          setMenuOpen(false);
          setResetModalOpen(true);
        }
      },
      [application, detailsPath, navigate, onEditApplication],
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
                    key: 'edit',
                    label: labelWithTooltip(
                      APPLICATIONS_UI.CARD.ACTIONS.EDIT,
                      canEdit
                        ? undefined
                        : APPLICATIONS_UI.CARD.ACTIONS.EDIT_PERMISSION_DENIED_TOOLTIP,
                    ),
                    icon: <EditOutlined />,
                    disabled: !canEdit,
                  },
                  { type: 'divider' as const },
                  {
                    key: 'reset',
                    label: labelWithTooltip(
                      APPLICATIONS_UI.CARD.ACTIONS.RESET,
                      canReset
                        ? undefined
                        : APPLICATIONS_UI.CARD.ACTIONS.RESET_PERMISSION_DENIED_TOOLTIP,
                    ),
                    icon: <ClearOutlined />,
                    danger: true,
                    disabled: !canReset,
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
