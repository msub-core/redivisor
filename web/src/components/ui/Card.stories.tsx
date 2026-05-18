import type { Meta, StoryObj } from '@storybook/react-vite';

import { Button } from './Button';
import { Card, CardBody, CardFooter, CardHeader } from './Card';

const meta: Meta<typeof Card> = {
  title: 'UI/Card',
  component: Card,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof Card>;

export const Basic: Story = {
  render: () => (
    <Card>
      <CardBody>
        <p className="text-sm text-[var(--color-app-fg)]">
          A bare card — useful when the content has its own heading or is
          standalone, like a marketing tile.
        </p>
      </CardBody>
    </Card>
  ),
};

export const WithHeader: Story = {
  render: () => (
    <Card>
      <CardHeader
        title="Summary"
        subtitle="Connection details and metadata"
        actions={<Button variant="secondary" size="sm">Edit</Button>}
      />
      <CardBody>
        <dl className="grid grid-cols-[10rem_1fr] gap-y-3 text-sm">
          <dt className="text-[var(--color-muted-fg)]">Topology</dt>
          <dd>standalone</dd>
          <dt className="text-[var(--color-muted-fg)]">Address</dt>
          <dd className="font-mono text-xs">10.0.1.42:6379</dd>
          <dt className="text-[var(--color-muted-fg)]">Role</dt>
          <dd>master</dd>
        </dl>
      </CardBody>
    </Card>
  ),
};

export const WithFooter: Story = {
  render: () => (
    <Card>
      <CardHeader title="Keys" subtitle="SCAN cursor 0 · 24,318 keys" />
      <CardBody>
        <p className="text-sm text-[var(--color-muted-fg)]">Body content area.</p>
      </CardBody>
      <CardFooter>
        <span>cursor 0 · end of scan</span>
        <div className="flex gap-2">
          <Button size="sm" variant="secondary" disabled>
            Previous
          </Button>
          <Button size="sm" variant="secondary">
            Next
          </Button>
        </div>
      </CardFooter>
    </Card>
  ),
};

export const FlushTable: Story = {
  render: () => (
    <Card>
      <CardHeader title="Backups" subtitle="Last 3 runs" />
      <table className="w-full text-sm">
        <thead>
          <tr className="text-left text-[10px] tracking-wider text-[var(--color-fg-faint)] uppercase">
            <th className="px-5 py-2.5">Started</th>
            <th className="px-5 py-2.5">Size</th>
            <th className="px-5 py-2.5">Status</th>
          </tr>
        </thead>
        <tbody>
          {[1, 2, 3].map((i) => (
            <tr key={i} className="border-t border-[var(--color-border)]">
              <td className="px-5 py-2.5 font-mono text-xs">2026-05-1{i} 02:00:0{i}</td>
              <td className="px-5 py-2.5 font-mono text-xs">184.{i} MB</td>
              <td className="px-5 py-2.5 text-xs text-[var(--color-success)]">ok</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  ),
};
