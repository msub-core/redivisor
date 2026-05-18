import { forwardRef, type TextareaHTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  invalid?: boolean;
  mono?: boolean;
}

const base =
  'block w-full resize-y rounded-md border bg-[var(--color-app)] px-3 py-2 text-sm ' +
  'text-[var(--color-app-fg)] placeholder:text-[var(--color-fg-faint)] ' +
  'transition-colors focus:outline-none ' +
  'disabled:cursor-not-allowed disabled:opacity-50';

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ invalid, mono, className, rows = 4, ...rest }, ref) => (
    <textarea
      ref={ref}
      rows={rows}
      aria-invalid={invalid || undefined}
      className={cn(
        base,
        invalid
          ? 'border-[var(--color-danger)] focus:border-[var(--color-danger)]'
          : 'border-[var(--color-border-strong)] focus:border-[var(--color-accent)]',
        mono && 'font-mono text-[14px]',
        className,
      )}
      {...rest}
    />
  ),
);
Textarea.displayName = 'Textarea';
