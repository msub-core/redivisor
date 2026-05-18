import type { ComponentType, ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface EmptyStateProps {
  icon?: ComponentType<{ size?: number; className?: string }>;
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
}

// EmptyState is the "no rows", "no instances yet", "first-run" panel.
// Use it inside a <Card> body or a section so it carries the card's
// border and surface instead of floating.
export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
  className,
}: EmptyStateProps) {
  return (
    <div className={cn('flex flex-col items-center gap-2 px-6 py-12 text-center', className)}>
      {Icon ? (
        <Icon size={24} className="mb-1 text-[var(--color-fg-faint)]" aria-hidden />
      ) : null}
      <div className="text-sm font-medium text-[var(--color-app-fg)]">{title}</div>
      {description ? (
        <p className="max-w-sm text-xs text-[var(--color-muted-fg)]">{description}</p>
      ) : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  );
}
