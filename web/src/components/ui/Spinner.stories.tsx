import type { Meta, StoryObj } from '@storybook/react-vite';

import { Spinner } from './Spinner';

const meta: Meta<typeof Spinner> = {
  title: 'UI/Spinner',
  component: Spinner,
  args: { size: 'md' },
  argTypes: {
    size: { control: 'inline-radio', options: ['sm', 'md', 'lg'] },
  },
};

export default meta;
type Story = StoryObj<typeof Spinner>;

export const Playground: Story = {};

export const Sizes: Story = {
  render: () => (
    <div className="flex items-end gap-6 text-[var(--color-app-fg)]">
      <Spinner size="sm" />
      <Spinner size="md" />
      <Spinner size="lg" />
    </div>
  ),
};

export const Tinted: Story = {
  render: () => (
    <div className="flex items-center gap-6">
      <span className="text-[var(--color-accent)]"><Spinner size="md" /></span>
      <span className="text-[var(--color-success)]"><Spinner size="md" /></span>
      <span className="text-[var(--color-danger)]"><Spinner size="md" /></span>
    </div>
  ),
};
