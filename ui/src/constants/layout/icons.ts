import {
  AiOutlineCluster,
  AiOutlineAppstore,
  AiOutlineApi,
  AiOutlineHome,
  AiOutlineUser,
  AiOutlineTeam,
  AiFillTag,
  AiOutlineFileText,
  AiOutlineCalendar,
  AiOutlineCheckCircle,
  AiOutlineAlert,
  AiOutlineSetting,
  AiOutlineSafetyCertificate,
  AiOutlineTags,
} from 'react-icons/ai';
import { BsFillCpuFill, BsMemory, BsKey, BsIntersect } from 'react-icons/bs';
import { TbUserKey } from 'react-icons/tb';
import { LuContainer } from 'react-icons/lu';

export const Icons = {
  Home: AiOutlineHome,
  Role: TbUserKey,
  Grouper: AiOutlineCluster,
  Workload: AiOutlineAppstore,
  Application: BsIntersect,
  Insights: AiOutlineAlert,
  Bridge: AiOutlineApi,
  User: AiOutlineUser,
  Group: AiOutlineTeam,
  Category: AiOutlineTags,
  ProtectionPlans: AiOutlineSafetyCertificate,
  Settings: AiOutlineSetting,
  Passkey: BsKey,
  ViewFieldName: AiFillTag,
  ViewFieldDescription: AiOutlineFileText,
  ViewFieldDate: AiOutlineCalendar,
  Cpu: BsFillCpuFill,
  Memory: BsMemory,
  Qos: AiOutlineCheckCircle,
  Container: LuContainer,
  /** Restore / rollback to saved snapshot (backup-restore metaphor). */
} as const;

export const STATUS_DOT = { width: 8, height: 8, borderRadius: '50%', flexShrink: 0 } as const;

// The health indicator's dot, beside its 12px label.
export const HEALTH_DOT_PX = 6;
