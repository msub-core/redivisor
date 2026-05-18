import type { Meta, StoryObj } from '@storybook/react-vite';

import { Input } from './Input';

const meta: Meta<typeof Input> = {
  title: 'UI/Input',
  component: Input,
  args: {
    placeholder: 'prod-cache-01',
    disabled: false,
    invalid: false,
  },
};

export default meta;
type Story = StoryObj<typeof Input>;

export const Default: Story = {};

export const Mono: Story = {
  args: { mono: true, placeholder: 'match e.g. session:*', defaultValue: 'session:*' },
};

export const Invalid: Story = {
  args: { invalid: true, defaultValue: 'bad-value' },
};

export const Disabled: Story = {
  args: { disabled: true, defaultValue: 'frozen' },
};

export const Sizes: Story = {
  render: () => (
    <div className="flex max-w-md flex-col gap-3">
      <Input placeholder="default height (h-9)" />
      <Input placeholder="full-width inside a card" />
    </div>
  ),
};
