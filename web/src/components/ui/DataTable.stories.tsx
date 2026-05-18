import type { Meta, StoryObj } from '@storybook/react-vite';

import { Card, CardHeader } from './Card';
import { Chip } from './Chip';
import { DataTable } from './DataTable';
import { EmptyState } from './EmptyState';

const meta: Meta<typeof DataTable> = {
  title: 'UI/DataTable',
  component: DataTable,
  parameters: { layout: 'padded' },
};

export default meta;
type Row = { started: string; trigger: 'cron' | 'web'; size: string; duration: string; status: 'ok' | 'failed' };
type Story = StoryObj<typeof DataTable<Row>>;

const sampleRows: Row[] = [
  { started: '2026-05-18 02:00:04', trigger: 'cron', size: '184.2 MB', duration: '00:03:21', status: 'ok' },
  { started: '2026-05-17 02:00:08', trigger: 'cron', size: '183.9 MB', duration: '00:03:18', status: 'ok' },
  { started: '2026-05-16 17:42:11', trigger: 'web', size: '183.7 MB', duration: '00:03:14', status: 'ok' },
];

export const Backups: Story = {
  render: () => (
    <Card>
      <CardHeader title="Backups" subtitle="Last 3 runs" />
      <DataTable<Row>
        rowKey={(r) => r.started}
        rows={sampleRows}
        columns={[
          { key: 'started', header: 'Started', cell: (r) => <span className="font-mono text-xs">{r.started}</span> },
          {
            key: 'trigger',
            header: 'Trigger',
            width: 'w-24',
            cell: (r) => <Chip tone={r.trigger === 'web' ? 'accent' : 'neutral'}>{r.trigger}</Chip>,
          },
          { key: 'size', header: 'Size', width: 'w-28', cell: (r) => <span className="font-mono text-xs">{r.size}</span> },
          { key: 'duration', header: 'Duration', width: 'w-28', cell: (r) => <span className="font-mono text-xs">{r.duration}</span> },
          {
            key: 'status',
            header: 'Status',
            width: 'w-20',
            cell: (r) => <Chip tone={r.status === 'ok' ? 'success' : 'danger'} dot>{r.status}</Chip>,
          },
        ]}
      />
    </Card>
  ),
};

export const Empty: Story = {
  render: () => (
    <Card>
      <CardHeader title="Backups" />
      <DataTable<Row>
        rowKey={(r) => r.started}
        rows={[]}
        columns={[{ key: 'started', header: 'Started', cell: (r) => r.started }]}
        empty={
          <EmptyState
            title="No backups yet"
            description="Trigger a run from the instance detail page or wait for the next scheduled window."
          />
        }
      />
    </Card>
  ),
};
