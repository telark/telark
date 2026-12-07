import React from 'react';
import { Tag } from 'antd';
import type { SelectProps } from 'antd';
import { FieldError } from '../../../../components/display/inputs';
import { ActionConfirmModal } from '../../../../components/display/modal';
import {
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  SPACING,
  getPillColor,
} from '../../../../constants';
import type { AnalyzerModel, AnalyzerModels, ModelFit } from '../../../insights';
import type { SettingsDetail } from '../../components/SettingsFields';
import CommandHint from './CommandHint';
import { INSIGHTS_GOVERNANCE_CONSTANTS as C } from './constants';

const { MODELS } = C;

// A model, or a tier's group of them (antd reads `options` as a group).
interface ModelOption {
  value?: string;
  label: string;
  model?: AnalyzerModel;
  options?: ModelOption[];
}

type KnownFit = Exclude<ModelFit, 'unknown'>;

// Amber for a model that may still run, red for one the runtime refuses.
const FIT_ACCENTS: Record<KnownFit, string> = {
  fits: DEFAULT_COLORS.SUCCESS,
  tight: DEFAULT_COLORS.WARNING,
  needs_memory: DEFAULT_COLORS.WARNING,
  needs_gpu: DEFAULT_COLORS.DANGER,
  needs_disk: DEFAULT_COLORS.DANGER,
};

/** Fits no runtime as it is: the server refuses the pull or the model can't load. */
export const installBlocked = (model?: AnalyzerModel): boolean =>
  model?.fit === 'needs_gpu' || model?.fit === 'needs_disk';

/** Why the model doesn't fit this runtime as it is; nothing for one that fits or whose fit is unknown. */
export const fitNote = (model?: AnalyzerModel): string | undefined =>
  !model || model.fit === 'fits' || model.fit === 'unknown'
    ? undefined
    : C.LABELS.MODEL_FIT_NOTES[model.fit];

export const formatModelSize = (bytes: number): string =>
  bytes >= MODELS.BYTES_PER_GB
    ? `${(bytes / MODELS.BYTES_PER_GB).toFixed(1)} GB`
    : `${Math.round(bytes / MODELS.BYTES_PER_MB)} MB`;

export const formatModelMemory = (mib: number): string =>
  `${(mib / MODELS.MIB_PER_GIB).toFixed(1)} GiB`;

const ModelFitTag: React.FC<{ fit: ModelFit }> = ({ fit }) =>
  fit === 'unknown' ? null : (
    <Tag color={getPillColor(FIT_ACCENTS[fit])}>{C.LABELS.MODEL_FIT_LABELS[fit]}</Tag>
  );

const modelFacts = (model: AnalyzerModel): string =>
  [
    model.publisher,
    model.license.name || C.LABELS.MODEL_LICENSE_UNKNOWN,
    model.sizeBytes > 0 && formatModelSize(model.sizeBytes),
    model.memoryMiB > 0 && `${formatModelMemory(model.memoryMiB)} memory`,
  ]
    .filter(Boolean)
    .join(MODELS.FACTS_SEPARATOR);

// Rendered in the Select's dropdown, a light surface in both themes.
const ModelOptionRow: React.FC<{ model: AnalyzerModel }> = ({ model }) => (
  <div
    style={{
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: SPACING.MD,
    }}
  >
    <div style={{ minWidth: 0 }}>
      <div style={{ fontWeight: FONT_WEIGHT.BOLD }}>{model.tag}</div>
      <div
        style={{
          color: DEFAULT_COLORS.TEXT_ON_SURFACE_MUTED,
          fontSize: FONT_SIZE.SM,
          fontWeight: FONT_WEIGHT.REGULAR,
          overflow: 'hidden',
          textOverflow: 'ellipsis',
        }}
      >
        {modelFacts(model)}
      </div>
    </div>
    <div style={{ display: 'flex', alignItems: 'center', gap: SPACING.S6, flexShrink: 0 }}>
      {model.recommended ? <Tag>{C.LABELS.MODEL_RECOMMENDED}</Tag> : null}
      {model.status === 'deprecated' ? <Tag>{C.LABELS.MODEL_DEPRECATED}</Tag> : null}
      <ModelFitTag fit={model.fit} />
    </div>
  </div>
);

export const renderModelOption: SelectProps<string, ModelOption>['optionRender'] = (option) =>
  option.data.model ? <ModelOptionRow model={option.data.model} /> : option.label;

const tierOf = (model: AnalyzerModel): string =>
  C.LABELS.MODEL_TIERS[model.tier] ?? C.LABELS.MODEL_TIER_OTHER;

/** The picker's groups: the models offered, the ones on the runtime, and always the selected one. */
export const buildModelOptions = (
  catalog: AnalyzerModels | null,
  selected: string,
): ModelOption[] => {
  const offered = (catalog?.models ?? []).filter(
    (m) => m.status === 'available' || m.installed || m.tag === selected,
  );
  const labels = [
    ...MODELS.TIER_ORDER.map((tier) => C.LABELS.MODEL_TIERS[tier]),
    C.LABELS.MODEL_TIER_OTHER,
  ];
  const groups = labels.map((label) => ({
    label,
    options: offered
      .filter((m) => tierOf(m) === label)
      .map((model): ModelOption => ({ value: model.tag, label: model.tag, model })),
  }));
  if (!offered.some((m) => m.tag === selected)) {
    groups[groups.length - 1].options.push({ value: selected, label: selected });
  }
  return groups.filter((group) => group.options.length > 0);
};

export const modelDetailsOf = (model: AnalyzerModel | undefined): SettingsDetail[] => {
  if (!model) return [];
  const source = `${MODELS.SOURCE_URL}${model.tag}`;
  const license = model.license.name || C.LABELS.MODEL_LICENSE_UNKNOWN;
  return [
    ...(model.sizeBytes > 0
      ? [{ label: C.LABELS.MODEL_DOWNLOAD_LABEL, value: formatModelSize(model.sizeBytes) }]
      : []),
    ...(model.memoryMiB > 0
      ? [
          {
            label: C.LABELS.MODEL_NEEDS_LABEL,
            value: (
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.SM }}>
                {C.LABELS.MODEL_NEEDS(formatModelMemory(model.memoryMiB), model.gpu)}
                <ModelFitTag fit={model.fit} />
              </span>
            ),
          },
        ]
      : []),
    {
      label: C.LABELS.MODEL_LICENSE_LABEL,
      value: model.license.url ? (
        <a href={model.license.url} target="_blank" rel="noreferrer">
          {license}
        </a>
      ) : (
        license
      ),
    },
    ...(model.status === 'custom'
      ? []
      : [
          {
            label: C.LABELS.MODEL_SOURCE_LABEL,
            value: (
              <a href={source} target="_blank" rel="noreferrer">
                {source.replace('https://', '')}
              </a>
            ),
          },
        ]),
  ];
};

interface ModelFitNotesProps {
  // An absent runtime shows how to install it, and has no size to compare a model with.
  absent: boolean;
  model: AnalyzerModel | undefined;
  catalog: AnalyzerModels | null;
  onCopyCommand: (command: string) => void;
}

// Why the picked model doesn't fit this runtime, and the commands that resize the runtime for it.
export const ModelFitNotes: React.FC<ModelFitNotesProps> = ({
  absent,
  model,
  catalog,
  onCopyCommand,
}) => {
  if (absent || !model || !catalog) return null;
  const profile = catalog.profiles.find((p) => p.name === model.profile);
  return (
    <>
      <FieldError warning message={fitNote(model)} />
      <FieldError warning message={model.warning} />
      <FieldError
        warning
        message={model.digestMatches === false ? C.LABELS.MODEL_DIGEST_WARNING : undefined}
      />
      {profile ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
          <CommandHint
            text={C.LABELS.PROFILE_CLI_TEXT}
            command={C.LABELS.PROFILE_CLI_COMMAND(profile.name)}
            onCopy={onCopyCommand}
          />
          <CommandHint
            text={C.LABELS.HELM_HINT_TEXT}
            command={C.LABELS.PROFILE_HELM_COMMAND(profile.set)}
            onCopy={onCopyCommand}
          />
        </div>
      ) : null}
      {catalog.managed ? null : (
        <div style={{ color: DEFAULT_COLORS.TEXT_MUTED }}>{C.LABELS.MODEL_UNMANAGED_HINT}</div>
      )}
    </>
  );
};

interface InstallConfirmProps {
  open: boolean;
  model: AnalyzerModel | undefined;
  onClose: () => void;
  onConfirm: () => Promise<void>;
}

// Asked before installing a model far beyond the runtime's memory, which only `needs_memory` opens.
export const InstallConfirm: React.FC<InstallConfirmProps> = ({
  open,
  model,
  onClose,
  onConfirm,
}) =>
  model ? (
    <ActionConfirmModal
      open={open}
      onClose={onClose}
      onConfirm={onConfirm}
      title={C.LABELS.INSTALL_CONFIRM_TITLE}
      action={C.LABELS.INSTALL_MODEL_BUTTON}
      resourceName=""
      customMessage={C.LABELS.INSTALL_CONFIRM_BODY(model.tag, formatModelMemory(model.memoryMiB))}
      note={C.LABELS.INSTALL_CONFIRM_NOTE(C.LABELS.PROFILE_CLI_COMMAND(model.profile))}
      confirmText={C.LABELS.INSTALL_MODEL_BUTTON}
      danger={false}
      getContainer={() => document.body}
    />
  ) : null;
