import type { Meta, StoryObj } from '@storybook/react-vite';

import { Checkbox } from './Checkbox';

const meta: Meta<typeof Checkbox> = {
  title: 'UI/Checkbox',
  component: Checkbox,
  args: { disabled: false },
};

export default meta;
type Story = StoryObj<typeof Checkbox>;

export const Basic: Story = {
  args: { label: 'I have stored the master key in a safe place' },
};

export const WithDescription: Story = {
  args: {
    label: 'Acknowledge master key risk',
    description:
      'Without the master key, no encrypted backup can be restored. Anthropic Vault, 1Password, or a sealed envelope all work.',
  },
};

export const Checked: Story = {
  args: { label: 'Notify me by email', defaultChecked: true },
};

export const Disabled: Story = {
  args: { label: 'SSO sign-in (coming soon)', disabled: true },
};

export const BareBox: Story = {
  args: {},
};
