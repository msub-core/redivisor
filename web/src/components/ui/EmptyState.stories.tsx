import type { Meta, StoryObj } from '@storybook/react-vite';
import { Database, Plus } from 'lucide-react';

import { Button } from './Button';
import { Card } from './Card';
import { EmptyState } from './EmptyState';

const meta: Meta<typeof EmptyState> = {
  title: 'UI/EmptyState',
  component: EmptyState,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof EmptyState>;

export const Basic: Story = {
  render: () => (
    <Card>
      <EmptyState title="No keys matched" description="Try a broader pattern or raise the COUNT." />
    </Card>
  ),
};

export const WithIconAndAction: Story = {
  render: () => (
    <Card>
      <EmptyState
        icon={Database}
        title="No instances yet"
        description="Connect a Redis instance to start scheduling backups and exploring keys."
        action={
          <Button size="sm">
            <Plus size={14} aria-hidden="true" />
            Add instance
          </Button>
        }
      />
    </Card>
  ),
};
