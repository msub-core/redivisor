import type { Meta, StoryObj } from '@storybook/react-vite';
import { MemoryRouter } from 'react-router-dom';

import { Button } from './Button';
import { PageHeader } from './PageHeader';

const meta: Meta<typeof PageHeader> = {
  title: 'UI/PageHeader',
  component: PageHeader,
  parameters: { layout: 'padded' },
  decorators: [(Story) => <MemoryRouter><Story /></MemoryRouter>],
};

export default meta;
type Story = StoryObj<typeof PageHeader>;

export const Basic: Story = {
  render: () => <PageHeader title="Instances" description="Connected Redis instances and their state." />,
};

export const WithMetaAndActions: Story = {
  render: () => (
    <PageHeader
      title="prod-cache-01"
      meta="8d7a3f4b-2e1c-4c9a-9f2d-1b7e6c8d4e0a"
      actions={
        <>
          <Button variant="secondary">Edit</Button>
          <Button variant="danger">Delete</Button>
          <Button>Run ping</Button>
        </>
      }
    />
  ),
};

export const WithBreadcrumbs: Story = {
  render: () => (
    <PageHeader
      breadcrumbs={[
        { label: 'Instances', to: '/instances' },
        { label: 'prod-cache-01' },
      ]}
      title="Health check"
      description="Synchronous PING + INFO snapshot. Drawer opens with full details."
    />
  ),
};
