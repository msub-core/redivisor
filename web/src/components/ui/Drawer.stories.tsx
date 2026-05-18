import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';

import { Button } from './Button';
import { Drawer, DrawerKV, DrawerSection } from './Drawer';

const meta: Meta<typeof Drawer> = {
  title: 'UI/Drawer',
  component: Drawer,
  parameters: { layout: 'centered' },
};

export default meta;
type Story = StoryObj<typeof Drawer>;

export const PingResult: Story = {
  render: () => {
    function Demo() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <Button onClick={() => setOpen(true)}>Open ping drawer</Button>
          <Drawer
            open={open}
            onClose={() => setOpen(false)}
            title="Ping result"
            meta="prod-cache-01 · 14s ago"
            footer={
              <div className="flex justify-end gap-2">
                <Button variant="secondary" size="sm">Copy as JSON</Button>
                <Button size="sm" onClick={() => setOpen(false)}>Ping again</Button>
              </div>
            }
          >
            <DrawerSection title="Response">
              <DrawerKV
                rows={[
                  ['ping', <span key="pong" className="text-[var(--color-success)]">PONG</span>],
                  ['round-trip', '0.82 ms'],
                ]}
              />
            </DrawerSection>
            <DrawerSection title="Server INFO">
              <DrawerKV
                rows={[
                  ['redis_version', '7.4.1'],
                  ['redis_mode', 'standalone'],
                  ['role', 'master'],
                  ['uptime', '14d 3h 18m'],
                  ['connected_clients', '12'],
                  ['used_memory', '328.42 MB'],
                  ['used_memory_peak', '412.10 MB'],
                  ['maxmemory_policy', 'allkeys-lru'],
                  ['ops_per_sec', '1204'],
                  ['hit_rate', '98.2%'],
                ]}
              />
            </DrawerSection>
          </Drawer>
        </>
      );
    }
    return <Demo />;
  },
};

export const Widths: Story = {
  render: () => {
    function Demo() {
      const [w, setW] = useState<'sm' | 'md' | 'lg' | null>(null);
      return (
        <div className="flex gap-2">
          <Button onClick={() => setW('sm')}>Small</Button>
          <Button onClick={() => setW('md')}>Medium</Button>
          <Button onClick={() => setW('lg')}>Large</Button>
          {w ? (
            <Drawer
              open
              onClose={() => setW(null)}
              title={`${w.toUpperCase()} drawer`}
              meta="demonstration only"
              width={w}
            >
              <p className="text-[var(--color-muted-fg)]">
                Body content scrolls inside the drawer when it overflows the viewport.
              </p>
            </Drawer>
          ) : null}
        </div>
      );
    }
    return <Demo />;
  },
};
