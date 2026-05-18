import { forwardRef, type InputHTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

type Variant = 'default' | 'danger';

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  variant?: Variant;
  invalid?: boolean;
  /** Add monospace styling for keys, IDs, addresses, etc. */
  mono?: boolean;
}

const base =
  'block h-9 w-full rounded-md border bg-[var(--color-app)] px-3 text-sm ' +
  'text-[var(--color-app-fg)] placeholder:text-[var(--color-fg-faint)] ' +
  'transition-colors focus:outline-none ' +
  'disabled:cursor-not-allowed disabled:opacity-50';

const variants: Record<Variant, string> = {
  default: 'border-[var(--color-border-strong)] focus:border-[var(--color-accent)]',
  danger: 'border-[var(--color-danger)] focus:border-[var(--color-danger)]',
};

export const Input = forwardRef<HTMLInputElement, InputProps>(
  ({ variant = 'default', invalid, mono, className, ...rest }, ref) => (
    <input
      ref={ref}
      aria-invalid={invalid || undefined}
      className={cn(
        base,
        variants[invalid ? 'danger' : variant],
        mono && 'font-mono text-[13px]',
        className,
      )}
      {...rest}
    />
  ),
);
Input.displayName = 'Input';
