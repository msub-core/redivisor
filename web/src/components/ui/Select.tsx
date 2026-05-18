import { ChevronDown } from 'lucide-react';
import { forwardRef, type SelectHTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  invalid?: boolean;
}

const base =
  'block h-9 w-full appearance-none rounded-md border bg-[var(--color-app)] pl-3 pr-8 ' +
  'text-sm text-[var(--color-app-fg)] transition-colors focus:outline-none ' +
  'disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer';

// Native <select> styled to match <Input>. Pure CSS chevron overlay —
// no third-party combobox dependency, keeps the bundle slim and
// preserves keyboard / a11y semantics for free.
export const Select = forwardRef<HTMLSelectElement, SelectProps>(
  ({ invalid, className, children, ...rest }, ref) => (
    <span className="relative inline-block w-full">
      <select
        ref={ref}
        aria-invalid={invalid || undefined}
        className={cn(
          base,
          invalid
            ? 'border-[var(--color-danger)] focus:border-[var(--color-danger)]'
            : 'border-[var(--color-border-strong)] focus:border-[var(--color-accent)]',
          className,
        )}
        {...rest}
      >
        {children}
      </select>
      <ChevronDown
        size={14}
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-[var(--color-muted-fg)]"
      />
    </span>
  ),
);
Select.displayName = 'Select';
