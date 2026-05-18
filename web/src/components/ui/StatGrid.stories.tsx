import type { Meta, StoryObj } from '@storybook/react-vite';

import { Card } from './Card';
import { StatGrid } from './StatGrid';

const meta: Meta<typeof StatGrid> = {
  title: 'UI/StatGrid',
  component: StatGrid,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof StatGrid>;

export const FourUp: Story = {
  render: () => (
    <Card>
      <StatGrid
        items={[
          { label: 'Status', value: 'healthy', meta: 'pinged 14s ago', tone: 'success' },
          { label: 'Memory', value: '328.4 MB', meta: 'peak 412 MB' },
          { label: 'Ops / sec', value: '1,204', meta: 'hit 98.2%', tone: 'accent' },
          { label: 'Keys', value: '24,318', meta: 'db0 · 12 clients' },
        ]}
      />
    </Card>
  ),
};

export const ThreeUp: Story = {
  render: () => (
    <Card>
      <StatGrid
        columns={3}
        items={[
          { label: 'Runs (24h)', value: '142' },
          { label: 'Failed', value: '0', tone: 'success' },
          { label: 'Avg size', value: '184 MB' },
        ]}
      />
    </Card>
  ),
};
