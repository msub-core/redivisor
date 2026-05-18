import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';

import { Field } from './Field';
import { Listbox, type ListboxOption } from './Listbox';

const meta: Meta<typeof Listbox> = {
  title: 'UI/Listbox',
  component: Listbox,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof Listbox>;

const localeOptions: ListboxOption[] = [
  { value: 'en', label: 'English' },
  { value: 'ko', label: '한국어' },
  { value: 'zh-CN', label: '简体中文' },
];

const topologyOptions: ListboxOption[] = [
  { value: 'standalone', label: 'Standalone', description: 'Single Redis instance.' },
  { value: 'replica', label: 'Replica set', description: 'Primary + read replicas.' },
  { value: 'cluster', label: 'Cluster', description: 'Hash-slot sharded cluster.', disabled: true },
];

export const Locale: Story = {
  render: () => {
    function Demo() {
      const [v, setV] = useState('ko');
      return (
        <div className="max-w-xs">
          <Field label="Language">
            <Listbox value={v} onChange={setV} options={localeOptions} ariaLabel="Language" />
          </Field>
        </div>
      );
    }
    return <Demo />;
  },
};

export const WithDescriptions: Story = {
  render: () => {
    function Demo() {
      const [v, setV] = useState('standalone');
      return (
        <div className="max-w-sm">
          <Field label="Topology">
            <Listbox value={v} onChange={setV} options={topologyOptions} ariaLabel="Topology" />
          </Field>
        </div>
      );
    }
    return <Demo />;
  },
};

export const Invalid: Story = {
  render: () => (
    <div className="max-w-xs">
      <Field label="Topology" error="Pick a supported topology">
        <Listbox value="" onChange={() => {}} options={topologyOptions} ariaLabel="Topology" invalid placeholder="Choose…" />
      </Field>
    </div>
  ),
};

export const Disabled: Story = {
  render: () => (
    <div className="max-w-xs">
      <Field label="Language">
        <Listbox value="en" onChange={() => {}} options={localeOptions} ariaLabel="Language" disabled />
      </Field>
    </div>
  ),
};
