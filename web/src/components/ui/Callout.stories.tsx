import type { Meta, StoryObj } from '@storybook/react-vite';

import { Callout } from './Callout';

const meta: Meta<typeof Callout> = {
  title: 'UI/Callout',
  component: Callout,
  parameters: { layout: 'padded' },
  args: { tone: 'info' },
  argTypes: {
    tone: { control: 'inline-radio', options: ['info', 'success', 'warning', 'danger'] },
  },
};

export default meta;
type Story = StoryObj<typeof Callout>;

export const Info: Story = {
  args: {
    title: 'Loopback access',
    children:
      'When the server is reached from 127.0.0.1, the setup token is skipped automatically.',
  },
};

export const Warning: Story = {
  args: {
    tone: 'warning',
    title: 'Master key is irrecoverable',
    children:
      'If the master key is lost, encrypted backups can no longer be decrypted. Store a copy outside this machine.',
  },
};

export const Danger: Story = {
  args: {
    tone: 'danger',
    title: 'Connection failed',
    children: 'No route to 10.0.1.42:6379. Check that the instance is reachable from this host.',
  },
};

export const Success: Story = {
  args: {
    tone: 'success',
    children: 'Backup ran successfully — 184.2 MB in 3m 21s.',
  },
};

export const Tones: Story = {
  render: () => (
    <div className="flex max-w-xl flex-col gap-3">
      <Callout tone="info">Info-only callout with no title.</Callout>
      <Callout tone="success" title="Saved">Settings updated.</Callout>
      <Callout tone="warning" title="Risky action">Continuing will overwrite the live key.</Callout>
      <Callout tone="danger" title="Permission denied">You need the admin role.</Callout>
    </div>
  ),
};
