import type { Meta, StoryObj } from '@storybook/react-vite';

import { Field } from './Field';
import { Select } from './Select';

const meta: Meta<typeof Select> = {
  title: 'UI/Select',
  component: Select,
  args: { disabled: false, invalid: false },
};

export default meta;
type Story = StoryObj<typeof Select>;

export const Default: Story = {
  render: (args) => (
    <div className="max-w-xs">
      <Select {...args} defaultValue="ko">
        <option value="en">English</option>
        <option value="ko">한국어</option>
        <option value="ja">日本語</option>
      </Select>
    </div>
  ),
};

export const Labelled: Story = {
  render: () => (
    <div className="max-w-xs">
      <Field label="Language">
        <Select defaultValue="ko">
          <option value="en">English</option>
          <option value="ko">한국어</option>
          <option value="ja">日本語</option>
        </Select>
      </Field>
    </div>
  ),
};

export const Invalid: Story = {
  args: { invalid: true },
  render: (args) => (
    <div className="max-w-xs">
      <Field label="Topology" error="Pick a supported topology">
        <Select {...args} defaultValue="">
          <option value="" disabled>Choose…</option>
          <option value="standalone">Standalone</option>
          <option value="cluster">Cluster</option>
        </Select>
      </Field>
    </div>
  ),
};
