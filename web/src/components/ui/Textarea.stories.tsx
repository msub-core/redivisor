import type { Meta, StoryObj } from '@storybook/react-vite';

import { Textarea } from './Textarea';

const meta: Meta<typeof Textarea> = {
  title: 'UI/Textarea',
  component: Textarea,
  args: {
    placeholder: 'Notes',
    rows: 4,
    invalid: false,
  },
};

export default meta;
type Story = StoryObj<typeof Textarea>;

export const Default: Story = {};

export const Mono: Story = {
  args: {
    mono: true,
    rows: 6,
    defaultValue: '# example.conf\nmaxmemory 512mb\nmaxmemory-policy allkeys-lru',
  },
};

export const Invalid: Story = {
  args: { invalid: true, defaultValue: 'bad config' },
};
