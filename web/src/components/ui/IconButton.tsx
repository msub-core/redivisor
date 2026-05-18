import { type ButtonHTMLAttributes, forwardRef } from 'react';

import { cn } from '@/lib/cn';

type Variant = 'ghost' | 'subtle' | 'outline';
type Size = 'sm' | 'md' | 'lg';

interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  'aria-label': string;
  variant?: Variant;
  size?: Size;
}

const base =
  'inline-flex shrink-0 cursor-pointer items-center justify-center ' +
  'rounded-md text-[var(--color-muted-fg)] transition-colors ' +
  'focus-visible:outline-none focus-visible:ring-2 ' +
  'focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 ' +
  'focus-visible:ring-offset-[var(--color-app)] ' +
  'disabled:cursor-not-allowed disabled:opacity-50';

const variants: Record<Variant, string> = {
  ghost: 'enabled:hover:bg-[var(--color-muted)] enabled:hover:text-[var(--color-app-fg)]',
  subtle:
    'bg-[var(--color-muted)] enabled:hover:bg-[var(--color-surface-2)] ' +
    'enabled:hover:text-[var(--color-app-fg)]',
  outline:
    'border border-[var(--color-border-strong)] bg-transparent ' +
    'enabled:hover:bg-[var(--color-muted)] enabled:hover:text-[var(--color-app-fg)]',
};

const sizes: Record<Size, string> = {
  sm: 'h-7 w-7 p-1',
  md: 'h-8 w-8 p-1.5',
  lg: 'h-9 w-9 p-2',
};

export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(
  ({ variant = 'ghost', size = 'md', className, type = 'button', ...rest }, ref) => (
    <button
      ref={ref}
      type={type}
      className={cn(base, variants[variant], sizes[size], className)}
      {...rest}
    />
  ),
);
IconButton.displayName = 'IconButton';
