import { AlertTriangle } from 'lucide-react';
import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface ErrorStateProps {
  title: ReactNode;
  description?: ReactNode;
  /** Machine-readable error code (e.g. "connect_failed"). Rendered in mono. */
  code?: string;
  action?: ReactNode;
  className?: string;
}

// ErrorState is the alert-styled twin of <EmptyState> for failures.
// Embed inside a Card body or a section.
export function ErrorState({ title, description, code, action, className }: ErrorStateProps) {
  return (
    <div
      role="alert"
      className={cn('flex flex-col items-center gap-2 px-6 py-12 text-center', className)}
    >
      <AlertTriangle size={24} aria-hidden className="mb-1 text-[var(--color-danger)]" />
      <div className="text-sm font-medium text-[var(--color-app-fg)]">{title}</div>
      {description ? (
        <p className="max-w-sm text-xs text-[var(--color-muted-fg)]">{description}</p>
      ) : null}
      {code ? (
        <p className="font-mono text-[11px] text-[var(--color-fg-faint)]">[{code}]</p>
      ) : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  );
}
