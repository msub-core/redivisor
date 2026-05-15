import { type ButtonHTMLAttributes, forwardRef } from 'react';

import { cn } from '@/lib/cn';

type Variant = 'ghost' | 'subtle';
type Size = 'sm' | 'md';

interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  'aria-label': string;
  variant?: Variant;
  size?: Size;
}

const base =
  'inline-flex items-center justify-center rounded-md text-[var(--color-muted-fg)] ' +
  'transition-colors focus-visible:outline-none focus-visible:ring-2 ' +
  'focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 ' +
  'focus-visible:ring-offset-[var(--color-app)] disabled:opacity-50';

const variants: Record<Variant, string> = {
  ghost: 'enabled:hover:bg-[var(--color-muted)]',
  subtle:
    'border border-[var(--color-border)] bg-transparent enabled:hover:bg-[var(--color-muted)]',
};

const sizes: Record<Size, string> = {
  sm: 'h-7 w-7 p-1',
  md: 'h-9 w-9 p-2',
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
