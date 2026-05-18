import { ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

interface StepperProps {
  steps: ReactNode[];
  /** 1-indexed current step. Steps before it render as completed. */
  current: number;
  className?: string;
}

// Stepper is the horizontal "1 · 2 · 3" indicator for multi-step
// flows. Stateless — the parent decides what "current" means and
// supplies the labels.
export function Stepper({ steps, current, className }: StepperProps) {
  return (
    <ol
      className={cn(
        'flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-[var(--color-muted-fg)]',
        className,
      )}
    >
      {steps.map((label, i) => {
        const n = i + 1;
        const active = n === current;
        const completed = n < current;
        const last = i === steps.length - 1;
        return (
          <li key={i} className="flex items-center gap-2">
            <span
              className={cn(
                'inline-flex h-5 w-5 items-center justify-center rounded-full border text-[11px] font-semibold',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-fg)]'
                  : completed
                    ? 'border-[var(--color-accent-soft-border)] bg-[var(--color-accent-soft)] text-[var(--color-accent)]'
                    : 'border-[var(--color-border)] text-[var(--color-fg-faint)]',
              )}
            >
              {n}
            </span>
            <span
              className={cn(
                active ? 'text-[var(--color-app-fg)]' : undefined,
                'tracking-tight',
              )}
            >
              {label}
            </span>
            {!last ? (
              <ChevronRight
                size={12}
                aria-hidden="true"
                className="text-[var(--color-fg-faint)]"
              />
            ) : null}
          </li>
        );
      })}
    </ol>
  );
}
