import React, { memo, useState } from 'react';
import { App as AntdApp, Button, Form, Input } from 'antd';
import type { Rule } from 'antd/es/form';
import SettingsCard from '../../../components/SettingsCard';
import { changeAdminPassword } from '../../../../auth/clients';
import { HTTP_STATUS } from '../../../../../constants';
import type { ExtendedAxiosError } from '../../../../../api/client/normalize';
import { PROFILE_SECTION_CONSTANTS } from '../constants';

const { ADMIN_PASSWORD_BYTES } = PROFILE_SECTION_CONSTANTS;
const LABELS = PROFILE_SECTION_CONSTANTS.LABELS.ADMIN_PASSWORD;

interface AdminPasswordValues {
  currentPassword: string;
  newPassword: string;
}

const byteLength = (value: string): number => new TextEncoder().encode(value).length;

const currentRules: Rule[] = [{ required: true, message: LABELS.CURRENT_REQUIRED }];
const newRules: Rule[] = [
  {
    validator: async (_rule, value: string | undefined) => {
      const bytes = byteLength(value ?? '');
      if (bytes < ADMIN_PASSWORD_BYTES.MIN || bytes > ADMIN_PASSWORD_BYTES.MAX) {
        throw new Error(LABELS.NEW_LENGTH);
      }
    },
  },
];

const failureMessage = (error: unknown): string =>
  (error as ExtendedAxiosError)?.normalized?.status === HTTP_STATUS.UNAUTHORIZED
    ? LABELS.CURRENT_WRONG
    : LABELS.ERROR;

// Single-admin mode only: the passwords live in the form until the request is sent.
const AdminPasswordForm: React.FC = memo(() => {
  const [form] = Form.useForm<AdminPasswordValues>();
  const [submitting, setSubmitting] = useState(false);
  const { message } = AntdApp.useApp();

  const handleFinish = async ({ currentPassword, newPassword }: AdminPasswordValues) => {
    setSubmitting(true);
    try {
      await changeAdminPassword(currentPassword, newPassword);
      form.resetFields();
      message.success(LABELS.SUCCESS);
    } catch (error) {
      message.error(failureMessage(error));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SettingsCard title={LABELS.CARD_TITLE} description={LABELS.CARD_DESCRIPTION}>
      <Form form={form} layout="vertical" onFinish={handleFinish} requiredMark={false}>
        <Form.Item
          name="currentPassword"
          label={LABELS.CURRENT_LABEL}
          rules={currentRules}
          className="form-item-compact"
        >
          <Input.Password autoComplete="current-password" />
        </Form.Item>
        <Form.Item
          name="newPassword"
          label={LABELS.NEW_LABEL}
          rules={newRules}
          className="form-item-compact"
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={submitting}>
          {LABELS.SUBMIT}
        </Button>
      </Form>
    </SettingsCard>
  );
});

AdminPasswordForm.displayName = 'AdminPasswordForm';

export default AdminPasswordForm;
