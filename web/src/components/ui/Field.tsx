import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface FieldProps {
  label: string;
  hint?: string;
  error?: string;
  children: ReactNode;
  className?: string;
}

// Field wraps a label + control + hint/error message. The native
// <label> wraps the control so click-to-focus works without needing
// htmlFor/id pairings. When an `error` is supplied the message renders
// in the danger color and replaces the hint — the inline-error pattern
// react-hook-form will plug into in stage 6.
export function Field({ label, hint, error, children, className }: FieldProps) {
  const message = error ?? hint;
  return (
    <label className={cn('flex flex-col gap-1.5 text-sm', className)}>
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      {children}
      {message ? (
        <span
          className={cn(
            'text-xs',
            error ? 'text-[var(--color-danger)]' : 'text-[var(--color-muted-fg)]',
          )}
        >
          {message}
        </span>
      ) : null}
    </label>
  );
}
