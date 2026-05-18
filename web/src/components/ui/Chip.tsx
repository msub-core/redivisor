import type { HTMLAttributes, ReactNode } from 'react';

import { cn } from '@/lib/cn';

type Tone = 'neutral' | 'accent' | 'success' | 'warning' | 'danger';

interface ChipProps extends HTMLAttributes<HTMLSpanElement> {
  tone?: Tone;
  /** Render a leading status dot. Picks up the chip's foreground color. */
  dot?: boolean;
  children: ReactNode;
}

const tones: Record<Tone, string> = {
  neutral:
    'border-[var(--color-border)] bg-[var(--color-surface-2)] text-[var(--color-muted-fg)]',
  accent:
    'border-[var(--color-accent-soft-border)] bg-[var(--color-accent-soft)] text-[var(--color-accent)]',
  success:
    'border-[color:var(--color-success)]/30 bg-[color:var(--color-success)]/10 text-[var(--color-success)]',
  warning:
    'border-[color:var(--color-warning)]/30 bg-[color:var(--color-warning)]/10 text-[var(--color-warning)]',
  danger:
    'border-[color:var(--color-danger)]/30 bg-[color:var(--color-danger)]/10 text-[var(--color-danger)]',
};

// Chip is a small status pill: round corners, low-saturation fill,
// optional leading dot. Use Chip for *states* (running, ok, failed);
// use <Tag> for *labels* (prod, cache, us-west-2).
export function Chip({ tone = 'neutral', dot, className, children, ...rest }: ChipProps) {
  return (
    <span
      className={cn(
        'inline-flex h-5 items-center gap-1 rounded-full border px-2 ' +
          'text-[11px] font-medium tracking-wider uppercase',
        tones[tone],
        className,
      )}
      {...rest}
    >
      {dot ? <span className="h-1.5 w-1.5 rounded-full bg-current" aria-hidden="true" /> : null}
      {children}
    </span>
  );
}
