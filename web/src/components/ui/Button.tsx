import { type ButtonHTMLAttributes, forwardRef } from 'react';

import { cn } from '@/lib/cn';

import { Spinner } from './Spinner';

type Variant = 'primary' | 'secondary' | 'subtle' | 'ghost' | 'danger';
type Size = 'sm' | 'md';

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
}

const base =
  'inline-flex shrink-0 cursor-pointer items-center justify-center gap-1.5 ' +
  'rounded-md font-medium whitespace-nowrap transition-colors ' +
  'focus-visible:outline-none focus-visible:ring-2 ' +
  'focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 ' +
  'focus-visible:ring-offset-[var(--color-app)] ' +
  'disabled:cursor-not-allowed disabled:opacity-50';

const variants: Record<Variant, string> = {
  primary:
    'bg-[var(--color-accent)] text-[var(--color-accent-fg)] ' +
    'enabled:hover:bg-[var(--color-accent-hover)]',
  secondary:
    'border border-[var(--color-border-strong)] bg-transparent text-[var(--color-app-fg)] ' +
    'enabled:hover:bg-[var(--color-muted)] enabled:hover:border-[var(--color-fg-faint)]',
  subtle:
    'bg-[var(--color-muted)] text-[var(--color-app-fg)] ' +
    'enabled:hover:bg-[var(--color-surface-2)]',
  ghost:
    'bg-transparent text-[var(--color-muted-fg)] ' +
    'enabled:hover:bg-[var(--color-muted)] enabled:hover:text-[var(--color-app-fg)]',
  danger:
    'border border-[color:var(--color-danger)]/30 bg-transparent text-[var(--color-danger)] ' +
    'enabled:hover:bg-[color:var(--color-danger)]/10 enabled:hover:border-[color:var(--color-danger)]/60',
};

const sizes: Record<Size, string> = {
  sm: 'h-8 px-3 text-xs',
  md: 'h-9 px-3.5 text-sm',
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
