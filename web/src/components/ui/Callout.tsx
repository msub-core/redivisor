import { AlertTriangle, CheckCircle2, Info, XOctagon } from 'lucide-react';
import type { ComponentType, ReactNode } from 'react';

import { cn } from '@/lib/cn';

type Tone = 'info' | 'success' | 'warning' | 'danger';

interface CalloutProps {
  tone?: Tone;
  title?: ReactNode;
  children: ReactNode;
  className?: string;
  /** Hide the leading icon (useful when the body is one short sentence). */
  hideIcon?: boolean;
}

const config: Record<Tone, { wrap: string; icon: ComponentType<{ size?: number }> }> = {
  info: {
    wrap: 'border-[var(--color-border)] bg-[var(--color-surface-2)] text-[var(--color-app-fg)]',
    icon: Info,
  },
  success: {
    wrap:
      'border-[color:var(--color-success)]/30 bg-[color:var(--color-success)]/10 text-[var(--color-app-fg)]',
    icon: CheckCircle2,
  },
  warning: {
    wrap:
      'border-[color:var(--color-warning)]/30 bg-[color:var(--color-warning)]/10 text-[var(--color-app-fg)]',
    icon: AlertTriangle,
  },
  danger: {
    wrap:
      'border-[color:var(--color-danger)]/30 bg-[color:var(--color-danger)]/10 text-[var(--color-app-fg)]',
    icon: XOctagon,
  },
};

// Callout is a boxed message — info notes, warnings about risky actions,
// danger banners. Use Chip/Tag for inline state; Callout when the
// message deserves its own block.
export function Callout({ tone = 'info', title, children, className, hideIcon }: CalloutProps) {
  const { wrap, icon: Icon } = config[tone];
  return (
    <div
      className={cn('flex gap-3 rounded-md border p-3.5 text-sm', wrap, className)}
      role={tone === 'danger' ? 'alert' : 'note'}
    >
      {hideIcon ? null : (
        <Icon
          size={16}
          aria-hidden="true"
          className={cn(
            'mt-0.5 shrink-0',
            tone === 'info' && 'text-[var(--color-muted-fg)]',
            tone === 'success' && 'text-[var(--color-success)]',
            tone === 'warning' && 'text-[var(--color-warning)]',
            tone === 'danger' && 'text-[var(--color-danger)]',
          )}
        />
      )}
      <div className="min-w-0 flex-1">
        {title ? <div className="font-medium">{title}</div> : null}
        <div className={cn(title && 'mt-1', 'text-[var(--color-muted-fg)]')}>{children}</div>
      </div>
    </div>
  );
}
