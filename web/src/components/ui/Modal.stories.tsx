import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';

import { Button } from './Button';
import { Modal } from './Modal';

const meta: Meta<typeof Modal> = {
  title: 'UI/Modal',
  component: Modal,
  parameters: { layout: 'centered' },
};

export default meta;
type Story = StoryObj<typeof Modal>;

export const Basic: Story = {
  render: () => {
    function Demo() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <Button onClick={() => setOpen(true)}>Open modal</Button>
          <Modal open={open} onClose={() => setOpen(false)} title="Delete prod-cache-01">
            <p className="text-[var(--color-muted-fg)]">
              This will permanently remove the instance and stop its backup schedule.
              Existing backups are kept according to the retention policy.
            </p>
            <div className="mt-5 flex justify-end gap-2">
              <Button variant="secondary" size="sm" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button variant="danger" size="sm" onClick={() => setOpen(false)}>
                Delete instance
              </Button>
            </div>
          </Modal>
        </>
      );
    }
    return <Demo />;
  },
};
