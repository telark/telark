import React, { useState } from 'react';
import { useSelector } from 'react-redux';
import { Form, Select, Typography, type SelectProps } from 'antd';
import { InfoCircleOutlined } from '@ant-design/icons';
import {
  DEFAULT_COLORS,
  DOCS_LINKS,
  HAIRLINE,
  SPACING,
  FONT_SIZE,
  RADIUS,
  FONT_WEIGHT,
  INPUT_LIMITS,
  KEYBOARD_TOOLTIP_TRIGGER,
} from '../../../../../constants';
import {
  PROTECTION_PLANS_CONSTANTS as PPC,
  POLICY_CHIP_LABEL,
  POLICY_PARAM_LIMITS,
} from '../../constants/protectionPlans';
import { inputGuard } from '../../../../../utils/helpers/inputGuard';
import type { PlanMode, PlanTemplate } from '../../models';
import { selectPlanEnforcementAvailable } from '../../store';
import Section from '../../../../../components/display/sections/Section';
import { FieldError } from '../../../../../components/display/inputs';
import { FancySpinner } from '../../../../../components/animation';
import type { PolicyEntry } from './types';
import { FORM_ITEM_CLASS } from './types';
import { paramError } from '../../utils/planFormValues';

const { SECTIONS, FORM } = PPC.CREATE_PAGE;

// Backend template names say "Block …" even in audit mode, so the picker names the operation.
const templateLabel = (t: PlanTemplate): string => POLICY_CHIP_LABEL[t.id] ?? t.name;

interface PoliciesSectionProps {
  policies: PolicyEntry[];
  availableTemplates: PlanTemplate[];
  templates: PlanTemplate[];
  templatesLoading: boolean;
  onPoliciesChange: (policies: PolicyEntry[]) => void;
  onPolicyParamChange: (index: number, key: string, values: string[]) => void;
  disabled?: boolean;
}

const MODE_NOTES: Record<PlanMode, string> = {
  audit: FORM.AUDIT_WARNING,
  enforce: FORM.ENFORCE_WARNING,
};

// Under the mode select, the line a field error takes, saying what the picked mode does. Without a
// policy engine no mode blocks anything, so the note says the plan only records.
const ModeNote: React.FC = () => {
  const mode = Form.useWatch('mode') as PlanMode | undefined;
  const enforcementAvailable = useSelector(selectPlanEnforcementAvailable);
  const note = enforcementAvailable ? mode && MODE_NOTES[mode] : FORM.RECORDING_ONLY_WARNING;
  return <FieldError warning message={note} />;
};

const PoliciesSection: React.FC<PoliciesSectionProps> = ({
  policies,
  availableTemplates,
  templates,
  templatesLoading,
  onPoliciesChange,
  onPolicyParamChange,
  disabled = false,
}) => {
  // The body unmounts with the panel, so each open starts untouched. A submit can't happen
  // with no policy (its button is disabled), so touching is the only way to reach the error.
  const [touched, setTouched] = useState(false);
  const showRequired = touched && policies.length === 0;
  const renderOption: SelectProps['optionRender'] = (option) => (
    <div>
      <div>{option.label}</div>
      <Typography.Text type="secondary" style={{ fontSize: FONT_SIZE.SM }}>
        {templates.find((t) => t.id === option.value)?.description}
      </Typography.Text>
    </div>
  );
  return (
    <Section
      title={SECTIONS.POLICIES_TITLE}
      subtitle={SECTIONS.POLICIES_DESCRIPTION}
      content={
        templatesLoading ? (
          <FancySpinner size={14} />
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: SPACING.MD }}>
            <Form.Item
              name="mode"
              label={FORM.MODE_LABEL}
              style={{ marginBottom: SPACING.NONE }}
              className={FORM_ITEM_CLASS}
              tooltip={{
                title: (
                  <Typography.Link
                    href={DOCS_LINKS.AUDIT_AND_ENFORCE.HREF}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {DOCS_LINKS.AUDIT_AND_ENFORCE.LABEL}
                  </Typography.Link>
                ),
                icon: (
                  <InfoCircleOutlined
                    tabIndex={0}
                    aria-label={DOCS_LINKS.AUDIT_AND_ENFORCE.LABEL}
                  />
                ),
                trigger: KEYBOARD_TOOLTIP_TRIGGER,
              }}
              extra={<ModeNote />}
            >
              <Select
                options={PPC.CREATE_PAGE.MODE_OPTIONS}
                style={{ width: '100%' }}
                disabled={disabled}
              />
            </Form.Item>
            <Form.Item
              label={FORM.POLICIES_LABEL}
              style={{ marginBottom: SPACING.NONE }}
              className={FORM_ITEM_CLASS}
              validateStatus={showRequired ? 'error' : ''}
              help={showRequired ? FORM.POLICIES_REQUIRED_ERROR : undefined}
              required
            >
              <Select
                mode="multiple"
                notFoundContent={FORM.POLICIES_EMPTY}
                placeholder={FORM.ADD_POLICY_BUTTON}
                style={{ width: '100%' }}
                value={policies.map((p) => p.templateID)}
                disabled={disabled}
                options={availableTemplates.map((t) => ({ value: t.id, label: templateLabel(t) }))}
                optionRender={renderOption}
                onBlur={() => setTouched(true)}
                onChange={(selectedIds: string[]) => {
                  setTouched(true);
                  onPoliciesChange(
                    selectedIds.map((id) => {
                      const existing = policies.find((p) => p.templateID === id);
                      if (existing) return existing;
                      const tpl = templates.find((t) => t.id === id);
                      const initialParams: Record<string, string[]> = {};
                      tpl?.params?.forEach((p) => {
                        initialParams[p.key] = [];
                      });
                      return { templateID: id, params: initialParams };
                    }),
                  );
                }}
                filterOption={(input, option) =>
                  String(option?.label ?? '')
                    .toLowerCase()
                    .includes(input.toLowerCase())
                }
              />
            </Form.Item>

            {policies
              .filter((entry) => {
                const tpl = templates.find((t) => t.id === entry.templateID);
                return (tpl?.params?.length ?? 0) > 0;
              })
              .map((entry) => {
                const tpl = templates.find((t) => t.id === entry.templateID);
                if (!tpl) return null;
                const policyIndex = policies.findIndex((p) => p.templateID === entry.templateID);
                return (
                  <div
                    key={entry.templateID}
                    style={{
                      border: HAIRLINE.SURFACE_BORDER,
                      borderRadius: RADIUS.MD,
                      padding: SPACING.MD,
                    }}
                  >
                    <span
                      style={{
                        fontWeight: FONT_WEIGHT.SEMIBOLD,
                        fontSize: FONT_SIZE.MD,
                        display: 'block',
                        marginBottom: SPACING.SM,
                      }}
                    >
                      {templateLabel(tpl)}
                    </span>
                    {(tpl.params ?? []).map((param) => {
                      const error = paramError(entry, param);
                      const limit = POLICY_PARAM_LIMITS[param.key] ?? INPUT_LIMITS.IMAGE_PATTERN;
                      const guard = inputGuard(limit.MAX);
                      return (
                        <div key={param.key} style={{ marginTop: SPACING.SM }}>
                          <Typography.Text
                            style={{
                              fontSize: FONT_SIZE.SM,
                              fontWeight: FONT_WEIGHT.MEDIUM,
                              display: 'block',
                              marginBottom: SPACING.XS,
                            }}
                          >
                            {param.label}
                            {param.required && (
                              <span
                                style={{ color: DEFAULT_COLORS.DANGER, marginLeft: SPACING.XXS }}
                              >
                                *
                              </span>
                            )}
                          </Typography.Text>
                          <Select
                            mode="tags"
                            placeholder={param.placeholder ?? FORM.PARAM_PLACEHOLDER(param.label)}
                            value={entry.params[param.key] ?? []}
                            onChange={(vals: string[]) =>
                              onPolicyParamChange(
                                policyIndex,
                                param.key,
                                // maxLength only stops typing: a pasted value becomes a tag uncut.
                                vals
                                  .map((v) => guard.normalize(v).trim().slice(0, limit.MAX).trim())
                                  .filter(Boolean),
                              )
                            }
                            maxLength={guard.input.maxLength}
                            maxCount={limit.ITEMS}
                            style={{ width: '100%' }}
                            tokenSeparators={[',']}
                            disabled={disabled}
                            status={error ? 'error' : undefined}
                          />
                          <FieldError message={error} />
                          {param.description && (
                            <Typography.Text
                              type="secondary"
                              style={{
                                fontSize: FONT_SIZE.XS,
                                display: 'block',
                                marginTop: SPACING.XXS,
                              }}
                            >
                              {param.description}
                            </Typography.Text>
                          )}
                        </div>
                      );
                    })}
                  </div>
                );
              })}
          </div>
        )
      }
    />
  );
};

export default PoliciesSection;
