import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

export interface StatItem {
  label: ReactNode;
  value: ReactNode;
  meta?: ReactNode;
  /** Tint the value text with a status color. */
  tone?: 'neutral' | 'accent' | 'success' | 'warning' | 'danger';
}

interface StatGridProps {
  items: StatItem[];
  /** Number of columns at the largest breakpoint. Defaults to items.length. */
  columns?: 2 | 3 | 4;
  className?: string;
}

const toneText: Record<NonNullable<StatItem['tone']>, string> = {
  neutral: 'text-[var(--color-app-fg)]',
  accent: 'text-[var(--color-accent)]',
  success: 'text-[var(--color-success)]',
  warning: 'text-[var(--color-warning)]',
  danger: 'text-[var(--color-danger)]',
};

// 4-up columns by default; columns adjust at sm/md. Looks at home as
// the first block on a detail page — wrap it in a <Card> for the
// border and surface.
export function StatGrid({ items, columns = 4, className }: StatGridProps) {
  const cols = {
    2: 'sm:grid-cols-2',
    3: 'sm:grid-cols-2 lg:grid-cols-3',
    4: 'sm:grid-cols-2 lg:grid-cols-4',
  }[columns];

  return (
    <div className={cn('grid grid-cols-1 divide-[var(--color-border)]', cols, className)}>
      {items.map((item, i) => (
        <div
          key={i}
          className={cn(
            'px-5 py-4',
            // 1px dividers between cells without committing to direction
            i !== 0 && 'border-t border-[var(--color-border)] sm:border-t-0 sm:border-l',
          )}
        >
          <div className="text-[10px] font-medium tracking-wider text-[var(--color-fg-faint)] uppercase">
            {item.label}
          </div>
          <div
            className={cn(
              'mt-1.5 font-mono text-lg font-medium tracking-tight tabular-nums',
              toneText[item.tone ?? 'neutral'],
            )}
          >
            {item.value}
          </div>
          {item.meta ? (
            <div className="mt-0.5 text-xs text-[var(--color-muted-fg)]">{item.meta}</div>
          ) : null}
        </div>
      ))}
    </div>
  );
}
