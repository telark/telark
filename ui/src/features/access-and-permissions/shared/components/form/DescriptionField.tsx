import React, { useMemo } from 'react';
import { Form, Input } from 'antd';
import { SPACING } from '../../../../../constants';
import { inputGuard } from '../../../../../utils/helpers/inputGuard';

export interface DescriptionFieldProps {
  label: string;
  placeholder: string;
  maxLength: number;
  multiline?: boolean;
  marginBottom: number;
  disabled?: boolean;
}

/** The required description field of the group and role forms. */
const DescriptionField: React.FC<Readonly<DescriptionFieldProps>> = ({
  label,
  placeholder,
  maxLength,
  multiline,
  marginBottom,
  disabled,
}) => {
  const guard = useMemo(
    () => inputGuard(maxLength, { required: `Please enter ${label.toLowerCase()}`, multiline }),
    [maxLength, label, multiline],
  );

  return (
    <Form.Item
      name="description"
      label={label}
      required
      normalize={guard.normalize}
      rules={guard.rules}
      style={{ marginBottom }}
      className="form-item-compact no-asterisk"
    >
      <Input.TextArea
        {...guard.input}
        showCount
        autoSize={{ minRows: 2, maxRows: 6 }}
        placeholder={placeholder}
        disabled={disabled}
        // The counter sits beside the next field's label, so it needs no line of its own.
        style={{ marginBottom: SPACING.NONE }}
      />
    </Form.Item>
  );
};

export default DescriptionField;
