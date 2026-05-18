import type { Meta, StoryObj } from '@storybook/react-vite';

import { Chip } from './Chip';

const meta: Meta<typeof Chip> = {
  title: 'UI/Chip',
  component: Chip,
  args: { tone: 'neutral', dot: false, children: 'standalone' },
  argTypes: {
    tone: { control: 'inline-radio', options: ['neutral', 'accent', 'success', 'warning', 'danger'] },
  },
};

export default meta;
type Story = StoryObj<typeof Chip>;

export const Playground: Story = {};

export const Tones: Story = {
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <Chip tone="neutral">standalone</Chip>
      <Chip tone="accent">web</Chip>
      <Chip tone="success" dot>ok</Chip>
      <Chip tone="warning" dot>partial</Chip>
      <Chip tone="danger" dot>failed</Chip>
    </div>
  ),
};
