import { type ButtonHTMLAttributes, forwardRef } from 'react';

import { cn } from '@/lib/cn';

import { Spinner } from './Spinner';

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger';
type Size = 'sm' | 'md';

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
}

const base =
  'inline-flex items-center justify-center gap-2 rounded-md font-medium ' +
  'transition-colors focus-visible:outline-none focus-visible:ring-2 ' +
  'focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 ' +
  'focus-visible:ring-offset-[var(--color-app)] disabled:cursor-not-allowed ' +
  'disabled:opacity-50';

const variants: Record<Variant, string> = {
  primary: 'bg-[var(--color-accent)] text-[var(--color-accent-fg)] enabled:hover:opacity-90',
  secondary:
    'border border-[var(--color-border)] bg-transparent text-[var(--color-app-fg)] ' +
    'enabled:hover:bg-[var(--color-muted)]',
  ghost: 'bg-transparent text-[var(--color-app-fg)] enabled:hover:bg-[var(--color-muted)]',
  danger: 'bg-[var(--color-danger)] text-white enabled:hover:opacity-90',
};

const sizes: Record<Size, string> = {
  sm: 'h-8 px-3 text-xs',
  md: 'h-10 px-4 text-sm',
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  (
    {
      variant = 'primary',
      size = 'md',
      loading = false,
      className,
      disabled,
      type = 'button',
      children,
      ...rest
    },
    ref,
  ) => (
    <button
      ref={ref}
      type={type}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cn(base, variants[variant], sizes[size], className)}
      {...rest}
    >
      {loading ? <Spinner size="sm" /> : null}
      {children}
    </button>
  ),
);
Button.displayName = 'Button';
