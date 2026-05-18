import type { HTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

// Toolbar is a horizontal row of filters / actions that sits flush
// inside a <Card>, typically between the CardHeader and a table.
// It carries the surface-2 fill and bottom hairline so the body
// underneath reads as a separate region.
export function Toolbar({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center gap-2 border-b border-[var(--color-border)] ' +
          'bg-[var(--color-surface-2)] px-5 py-2.5',
        className,
      )}
      {...rest}
    />
  );
}

// ToolbarSpacer pushes subsequent children to the right.
export function ToolbarSpacer() {
  return <div className="flex-1" />;
}
