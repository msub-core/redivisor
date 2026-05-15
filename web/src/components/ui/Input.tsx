import { forwardRef, type InputHTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

type Variant = 'default' | 'danger';

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  variant?: Variant;
  invalid?: boolean;
}

const base =
  'block w-full rounded-md border bg-[var(--color-app)] px-3 py-2 text-sm ' +
  'text-[var(--color-app-fg)] placeholder:text-[var(--color-muted-fg)] ' +
  'focus:outline-none disabled:cursor-not-allowed disabled:opacity-50';

const variants: Record<Variant, string> = {
  default: 'border-[var(--color-border)] focus:border-[var(--color-accent)]',
  danger: 'border-[var(--color-border)] focus:border-[var(--color-danger)]',
};

export const Input = forwardRef<HTMLInputElement, InputProps>(
  ({ variant = 'default', invalid, className, ...rest }, ref) => (
    <input
      ref={ref}
      aria-invalid={invalid || undefined}
      className={cn(base, variants[invalid ? 'danger' : variant], className)}
      {...rest}
    />
  ),
);
Input.displayName = 'Input';
