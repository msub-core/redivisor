import type { Meta, StoryObj } from '@storybook/react-vite';
import { MoreHorizontal, Pencil, RefreshCw, Search, X } from 'lucide-react';

import { IconButton } from './IconButton';

const meta: Meta<typeof IconButton> = {
  title: 'UI/IconButton',
  component: IconButton,
  args: {
    'aria-label': 'Refresh',
    variant: 'ghost',
    size: 'md',
    disabled: false,
  },
  argTypes: {
    variant: { control: 'inline-radio', options: ['ghost', 'subtle', 'outline'] },
    size: { control: 'inline-radio', options: ['sm', 'md', 'lg'] },
  },
  render: (args) => (
    <IconButton {...args}>
      <RefreshCw size={14} aria-hidden="true" />
    </IconButton>
  ),
};

export default meta;
type Story = StoryObj<typeof IconButton>;

export const Playground: Story = {};

export const Variants: Story = {
  render: () => (
    <div className="flex items-center gap-3">
      <IconButton aria-label="Search" variant="ghost">
        <Search size={14} aria-hidden="true" />
      </IconButton>
      <IconButton aria-label="Edit" variant="subtle">
        <Pencil size={14} aria-hidden="true" />
      </IconButton>
      <IconButton aria-label="More" variant="outline">
        <MoreHorizontal size={14} aria-hidden="true" />
      </IconButton>
    </div>
  ),
};

export const Sizes: Story = {
  render: () => (
    <div className="flex items-center gap-3">
      <IconButton aria-label="Close sm" size="sm">
        <X size={12} aria-hidden="true" />
      </IconButton>
      <IconButton aria-label="Close md" size="md">
        <X size={14} aria-hidden="true" />
      </IconButton>
      <IconButton aria-label="Close lg" size="lg">
        <X size={16} aria-hidden="true" />
      </IconButton>
    </div>
  ),
};
