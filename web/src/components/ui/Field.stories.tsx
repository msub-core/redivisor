import type { Meta, StoryObj } from '@storybook/react-vite';

import { Field } from './Field';
import { Input } from './Input';

const meta: Meta<typeof Field> = {
  title: 'UI/Field',
  component: Field,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof Field>;

export const Basic: Story = {
  render: () => (
    <div className="max-w-md">
      <Field label="Display name">
        <Input placeholder="Mingyu" />
      </Field>
    </div>
  ),
};

export const WithHint: Story = {
  render: () => (
    <div className="max-w-md">
      <Field label="Username" hint="3–32 chars · letters, numbers, . _ -">
        <Input placeholder="mingyu" />
      </Field>
    </div>
  ),
};

export const WithError: Story = {
  render: () => (
    <div className="max-w-md">
      <Field label="Password" error="At least 8 characters required">
        <Input type="password" invalid defaultValue="abc" />
      </Field>
    </div>
  ),
};

export const RightSlot: Story = {
  render: () => (
    <div className="max-w-md">
      <Field label="Email" rightSlot="optional" hint="Used for password reset notifications only">
        <Input type="email" placeholder="you@example.com" />
      </Field>
    </div>
  ),
};
