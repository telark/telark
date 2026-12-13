import React from 'react';
import { Form } from 'antd';
import AnimationWrapper from './AnimationWrapper';
import { BUTTON_TEXTS, SLIDE_OUT } from '../../../../constants';
import type { SlideOutPanelProps } from '../../../../interfaces/layout/panels';
import { useSlideOutPanelForm } from '../../../../hooks/panel';

const SlideOutPanel: React.FC<SlideOutPanelProps> = React.memo(
  ({
    open,
    onClose,
    title,
    formContent,
    contentOnly = false,
    onSubmit = async () => {},
    onCancel = () => {},
    submitButtonText = '',
    loading = false,
    disabled = false,
    initialValues = {},
    cancelButtonText = BUTTON_TEXTS.CANCEL,
    width = 480,
    offsetX = 0,
    headerExtra,
    form: externalForm,
    onValuesChange,
    onFieldsChange,
  }) => {
    const { form, handleFinish, handleCancel } = useSlideOutPanelForm({
      open,
      initialValues,
      onSubmit,
      onClose,
      onCancel,
      form: externalForm,
      skip: contentOnly,
    });

    if (contentOnly) {
      return (
        <AnimationWrapper
          open={open}
          onClose={onClose}
          title={title}
          width={width}
          offsetX={offsetX}
          headerExtra={headerExtra}
        >
          {formContent}
        </AnimationWrapper>
      );
    }

    return (
      <Form
        form={form}
        layout="vertical"
        // Enter in a form's only text field submits it without the button, so Save off is checked here.
        onFinish={disabled ? undefined : handleFinish}
        initialValues={initialValues}
        onValuesChange={onValuesChange}
        onFieldsChange={onFieldsChange}
      >
        <AnimationWrapper
          open={open}
          onClose={onClose}
          title={title}
          width={width}
          offsetX={offsetX}
          headerExtra={headerExtra}
          footer={{
            onCancel: handleCancel,
            onPrimary: () => form.submit(),
            cancelLabel: cancelButtonText,
            primaryLabel: submitButtonText,
            primaryLoading: loading,
            primaryDisabled: disabled,
          }}
        >
          <div style={SLIDE_OUT.FORM_CONTENT}>{formContent}</div>
        </AnimationWrapper>
      </Form>
    );
  },
);

SlideOutPanel.displayName = 'SlideOutPanel';

export default SlideOutPanel;
