import type { Meta, StoryObj } from '@storybook/react-vite';

import { Tag } from './Tag';

const meta: Meta<typeof Tag> = {
  title: 'UI/Tag',
  component: Tag,
  args: { tone: 'neutral', children: 'prod' },
  argTypes: {
    tone: { control: 'inline-radio', options: ['neutral', 'accent'] },
  },
};

export default meta;
type Story = StoryObj<typeof Tag>;

export const Playground: Story = {};

export const Row: Story = {
  render: () => (
    <div className="flex flex-wrap items-center gap-1.5">
      <Tag tone="accent">prod</Tag>
      <Tag>cache</Tag>
      <Tag>us-west-2</Tag>
      <Tag>v1</Tag>
    </div>
  ),
};
