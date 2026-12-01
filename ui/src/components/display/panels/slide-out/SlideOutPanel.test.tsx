import { Form, Input } from 'antd';
import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderApp } from '../../../../test';
import SlideOutPanel from './SlideOutPanel';

const FIELD = 'Name';

describe('slide-out form panel', () => {
  it.each([
    ['submits', false, 1],
    ['submits nothing while its save is off', true, 0],
  ])('%s on Enter in its only text field', async (_case, disabled, calls) => {
    const onSubmit = vi.fn();
    const { user } = renderApp(
      <SlideOutPanel
        open
        onClose={vi.fn()}
        title="Edit"
        submitButtonText="Save"
        disabled={disabled}
        onSubmit={onSubmit}
        formContent={
          <Form.Item name="name" label={FIELD}>
            <Input />
          </Form.Item>
        }
      />,
    );

    await user.type(await screen.findByLabelText(FIELD), 'x{Enter}');

    expect(onSubmit).toHaveBeenCalledTimes(calls);
  });
});
