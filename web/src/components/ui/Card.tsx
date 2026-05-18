import type { HTMLAttributes, ReactNode } from 'react';

import { cn } from '@/lib/cn';

// Card is the canonical "panel" container for the dashboard. It is
// intentionally headless — pass <CardHeader>/<CardBody> children, or
// drop a table flush against the edges. The component does NOT add
// padding so embedded tables and toolbars can extend wall-to-wall.
export function Card({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'overflow-hidden rounded-lg border border-[var(--color-border)] bg-[var(--color-surface)]',
        className,
      )}
      {...rest}
    />
  );
}

interface CardHeaderProps {
  title: ReactNode;
  subtitle?: ReactNode;
  actions?: ReactNode;
  className?: string;
}

export function CardHeader({ title, subtitle, actions, className }: CardHeaderProps) {
  return (
    <div
      className={cn(
        'flex items-start justify-between gap-4 border-b border-[var(--color-border)] px-5 py-3.5',
        className,
      )}
    >
      <div className="min-w-0">
        <div className="truncate text-sm font-semibold tracking-tight text-[var(--color-app-fg)]">
          {title}
        </div>
        {subtitle ? (
          <div className="mt-0.5 truncate text-xs text-[var(--color-muted-fg)]">{subtitle}</div>
        ) : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
    </div>
  );
}

export function CardBody({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('px-5 py-4', className)} {...rest} />;
}

// CardFooter — used for action rows below table bodies (pagination, etc).
export function CardFooter({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'flex items-center justify-between gap-3 border-t border-[var(--color-border)] bg-[var(--color-surface-2)] px-5 py-3 text-xs text-[var(--color-muted-fg)]',
        className,
      )}
      {...rest}
    />
  );
}
