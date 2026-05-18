import type { Meta, StoryObj } from '@storybook/react-vite';

import { Button } from './Button';
import { Card, CardHeader } from './Card';
import { Input } from './Input';
import { Toolbar, ToolbarSpacer } from './Toolbar';

const meta: Meta<typeof Toolbar> = {
  title: 'UI/Toolbar',
  component: Toolbar,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof Toolbar>;

export const InsideCard: Story = {
  render: () => (
    <Card>
      <CardHeader title="Keys" subtitle="SCAN cursor 0 · 24,318 keys" />
      <Toolbar>
        <Input mono placeholder="match e.g. session:*" className="max-w-xs" />
        <Input type="number" defaultValue={50} className="w-24" />
        <Button size="sm">Apply</Button>
        <ToolbarSpacer />
        <Button size="sm" variant="secondary">Previous</Button>
        <Button size="sm" variant="secondary">Next</Button>
      </Toolbar>
      <div className="px-5 py-10 text-center text-xs text-[var(--color-muted-fg)]">
        (table body goes here)
      </div>
    </Card>
  ),
};
