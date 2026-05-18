import type { HTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

type Tone = 'neutral' | 'accent';

interface TagProps extends HTMLAttributes<HTMLSpanElement> {
  tone?: Tone;
}

const tones: Record<Tone, string> = {
  neutral:
    'border-[var(--color-border)] bg-[var(--color-surface-2)] text-[var(--color-muted-fg)]',
  accent:
    'border-[var(--color-accent-soft-border)] bg-[var(--color-accent-soft)] text-[var(--color-accent)]',
};

// Tag is a labelled mono-text pill. Use for editorial labels —
// instance tags, route names, identifiers. Pair with <Chip> for state.
export function Tag({ tone = 'neutral', className, ...rest }: TagProps) {
  return (
    <span
      className={cn(
        'inline-block rounded border px-1.5 py-0.5 font-mono text-[12px] leading-none',
        tones[tone],
        className,
      )}
      {...rest}
    />
  );
}
