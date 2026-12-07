import type React from 'react';
import { Tag } from 'antd';
import type { TableColumnType } from 'antd';
import type { Role, ColumnsArgs } from '../../../models';
import { ROLES_CONSTANTS as RPC } from '../../../constants';
import { generateColumn } from '../../../../../../components/display/table/utils';
import {
  DEFAULT_COLORS,
  EMPTY_VALUE,
  TAG_CLASS,
  FONT_WEIGHT,
  TRUNCATED_CELL_STYLE,
} from '../../../../../../constants';
import {
  AiOutlineCalendar,
  AiOutlineCheckCircle,
  AiOutlineTag,
  AiOutlineClockCircle,
  AiOutlineHourglass,
  AiOutlineFolder,
  AiOutlineCode,
  AiOutlineUser,
} from 'react-icons/ai';
import TimeAgo from '../../../../../../components/display/time/TimeAgo';
import { getCategoryName } from '../../../../categories/utils/helpers';
import { ActorDisplay } from '../../../../../../components/display/users';
import { ValidityDisplay } from '../../../../../../components/display/validity';

const titleStyle: React.CSSProperties = {
  ...TRUNCATED_CELL_STYLE,
  fontWeight: FONT_WEIGHT.BOLD,
  color: DEFAULT_COLORS.TEXT_PRIMARY,
};

export const Columns = ({
  onSort,
  activeSortKey,
  sortOrder,
  categories = [],
  users = [],
  usernamesById = {},
}: Omit<ColumnsArgs, 'onView' | 'onEdit' | 'onDelete'>): TableColumnType<Role>[] => {
  const isBuiltIn = (record: Role) => record.type === RPC.TYPE.BUILT_IN;
  const sortCtx = {
    activeSortKey: activeSortKey as string,
    sortOrder,
    onSort: onSort as (key: string) => void,
  };

  const getUserById = (userId?: string) => {
    if (!userId) return null;
    return users.find((u) => u.id === userId) || null;
  };
  return [
    generateColumn(
      {
        key: RPC.KEYS.NAME,
        label: RPC.LABELS.COLUMNS.ROLE_TITLE,
        align: 'left',
        width: RPC.SIZES.COLUMNS.ROLE_TITLE,
        render: (_: string, record: Role) => (
          <span style={titleStyle} title={record.name}>
            {record.name}
          </span>
        ),
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.TYPE,
        label: RPC.LABELS.COLUMNS.TYPE,
        icon: <AiOutlineTag />,
        width: RPC.SIZES.COLUMNS.TYPE,
        render: (_: unknown, record: Role) => (
          <Tag className={TAG_CLASS.MEDIUM}>{record.type ?? RPC.LABELS.CUSTOM_TYPE}</Tag>
        ),
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.STATUS,
        label: RPC.LABELS.COLUMNS.STATUS,
        icon: <AiOutlineCheckCircle />,
        width: RPC.SIZES.COLUMNS.STATUS,
        render: (status: string) => <Tag className={TAG_CLASS.MEDIUM}>{status}</Tag>,
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.CREATED_AT,
        label: RPC.LABELS.COLUMNS.CREATED,
        icon: <AiOutlineCalendar />,
        width: RPC.SIZES.COLUMNS.CREATED,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record))
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          return <TimeAgo date={record.creationDate} />;
        },
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.CREATED_BY,
        label: RPC.LABELS.COLUMNS.CREATED_BY,
        icon: <AiOutlineUser />,
        width: RPC.SIZES.COLUMNS.CREATED_BY,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record))
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          return (
            <div style={{ display: 'flex', justifyContent: 'center' }}>
              <ActorDisplay
                actor={record.createdBy}
                user={getUserById(record.createdBy)}
                usernamesById={usernamesById}
                size="small"
              />
            </div>
          );
        },
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.LAST_UPDATE,
        label: RPC.LABELS.COLUMNS.LAST_UPDATE,
        icon: <AiOutlineClockCircle />,
        width: RPC.SIZES.COLUMNS.LAST_UPDATE,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record) || !record.lastUpdateDate) {
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          }
          return <TimeAgo date={record.lastUpdateDate} />;
        },
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.VALIDITY,
        label: RPC.LABELS.COLUMNS.VALIDITY,
        icon: <AiOutlineHourglass />,
        width: RPC.SIZES.COLUMNS.VALIDITY,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record))
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          return (
            <span style={{ color: DEFAULT_COLORS.TEXT_PRIMARY }}>
              <ValidityDisplay validity={record.validity} record={record} />
            </span>
          );
        },
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.CATEGORY,
        label: RPC.LABELS.COLUMNS.CATEGORY,
        icon: <AiOutlineFolder />,
        width: RPC.SIZES.COLUMNS.CATEGORY,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record))
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          const categoryName = getCategoryName(record.categoryRef, categories);
          return <Tag className={TAG_CLASS.MEDIUM}>{categoryName}</Tag>;
        },
      },
      sortCtx,
    ),
    generateColumn(
      {
        key: RPC.KEYS.VERSION,
        label: RPC.LABELS.COLUMNS.VERSION,
        icon: <AiOutlineCode />,
        width: RPC.SIZES.COLUMNS.VERSION,
        render: (_: unknown, record: Role) => {
          if (isBuiltIn(record))
            return <span style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{EMPTY_VALUE}</span>;
          return <Tag className={TAG_CLASS.MEDIUM}>{record.version || EMPTY_VALUE}</Tag>;
        },
      },
      sortCtx,
    ),
  ];
};
