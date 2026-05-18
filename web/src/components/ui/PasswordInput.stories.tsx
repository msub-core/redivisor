import type { Meta, StoryObj } from '@storybook/react-vite';

import { Field } from './Field';
import { PasswordInput } from './PasswordInput';

const meta: Meta<typeof PasswordInput> = {
  title: 'UI/PasswordInput',
  component: PasswordInput,
  args: {
    placeholder: 'At least 8 characters',
    autoComplete: 'new-password',
    invalid: false,
    disabled: false,
  },
};

export default meta;
type Story = StoryObj<typeof PasswordInput>;

export const Default: Story = {
  render: (args) => (
    <div className="max-w-sm">
      <Field label="Password" hint="At least 8 characters">
        <PasswordInput {...args} />
      </Field>
    </div>
  ),
};

export const Invalid: Story = {
  args: { invalid: true, defaultValue: 'abc' },
  render: (args) => (
    <div className="max-w-sm">
      <Field label="Password" error="At least 8 characters required">
        <PasswordInput {...args} />
      </Field>
    </div>
  ),
};

export const StartsVisible: Story = {
  args: { defaultVisible: true, defaultValue: 'redivisor!1' },
  render: (args) => (
    <div className="max-w-sm">
      <Field label="Password">
        <PasswordInput {...args} />
      </Field>
    </div>
  ),
};
