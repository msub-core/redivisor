import { Check } from 'lucide-react';
import { forwardRef, type InputHTMLAttributes, type ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'size'> {
  label?: ReactNode;
  description?: ReactNode;
}

// Checkbox is a labelled checkbox. The actual input stays a real
// <input type="checkbox"> for native form integration; the visible box
// is a sibling that mirrors its state via peer-checked utilities.
export const Checkbox = forwardRef<HTMLInputElement, CheckboxProps>(
  ({ label, description, className, ...rest }, ref) => {
    const box = (
      <span className="relative inline-flex shrink-0">
        <input
          ref={ref}
          type="checkbox"
          className={cn(
            'peer h-4 w-4 cursor-pointer appearance-none rounded ' +
              'border border-[var(--color-border-strong)] bg-[var(--color-app)] ' +
              'checked:border-[var(--color-accent)] checked:bg-[var(--color-accent)] ' +
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)] ' +
              'focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--color-app)] ' +
              'disabled:cursor-not-allowed disabled:opacity-50',
          )}
          {...rest}
        />
        <Check
          size={12}
          strokeWidth={3}
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 m-auto hidden text-[var(--color-accent-fg)] peer-checked:block"
        />
      </span>
    );

    if (!label && !description) {
      return <span className={className}>{box}</span>;
    }

    return (
      <label className={cn('flex cursor-pointer items-start gap-2.5 text-sm', className)}>
        <span className="mt-0.5">{box}</span>
        <span className="flex min-w-0 flex-col gap-0.5">
          {label ? <span className="text-[var(--color-app-fg)]">{label}</span> : null}
          {description ? (
            <span className="text-xs text-[var(--color-muted-fg)]">{description}</span>
          ) : null}
        </span>
      </label>
    );
  },
);
Checkbox.displayName = 'Checkbox';
