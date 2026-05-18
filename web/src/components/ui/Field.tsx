import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface FieldProps {
  label: ReactNode;
  hint?: ReactNode;
  error?: ReactNode;
  /** Optional element on the right of the label row (e.g. an "optional" tag). */
  rightSlot?: ReactNode;
  children: ReactNode;
  className?: string;
}

// Field wraps a label + control + hint/error message. The native
// <label> wraps the control so click-to-focus works without needing
// htmlFor/id pairings. When an `error` is supplied the message renders
// in the danger color and replaces the hint.
export function Field({ label, hint, error, rightSlot, children, className }: FieldProps) {
  const message = error ?? hint;
  return (
    <label className={cn('flex flex-col gap-1.5 text-sm', className)}>
      <span className="flex items-baseline justify-between gap-2 text-xs font-medium text-[var(--color-muted-fg)]">
        <span>{label}</span>
        {rightSlot ? <span className="text-[var(--color-fg-faint)]">{rightSlot}</span> : null}
      </span>
      {children}
      {message ? (
        <span
          className={cn(
            'text-xs',
            error ? 'text-[var(--color-danger)]' : 'text-[var(--color-fg-faint)]',
          )}
        >
          {message}
        </span>
      ) : null}
    </label>
  );
}
