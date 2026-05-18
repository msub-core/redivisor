import type { Meta, StoryObj } from '@storybook/react-vite';

import { Stepper } from './Stepper';

const meta: Meta<typeof Stepper> = {
  title: 'UI/Stepper',
  component: Stepper,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof Stepper>;

const labels = ['Token', 'Preferences', 'Master key', 'Account'];

export const Start: Story = {
  render: () => <Stepper steps={labels} current={1} />,
};

export const Mid: Story = {
  render: () => <Stepper steps={labels} current={3} />,
};

export const End: Story = {
  render: () => <Stepper steps={labels} current={4} />,
};
