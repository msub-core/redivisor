import type { Meta, StoryObj } from '@storybook/react-vite';

import { Button } from './Button';
import { Card } from './Card';
import { ErrorState } from './ErrorState';

const meta: Meta<typeof ErrorState> = {
  title: 'UI/ErrorState',
  component: ErrorState,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof ErrorState>;

export const Basic: Story = {
  render: () => (
    <Card>
      <ErrorState
        title="Failed to load backups"
        description="The server returned an error while listing backup runs for this instance."
        code="list_failed"
        action={
          <Button size="sm" variant="secondary">
            Retry
          </Button>
        }
      />
    </Card>
  ),
};
