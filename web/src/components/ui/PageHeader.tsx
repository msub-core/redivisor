import { ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';

import { cn } from '@/lib/cn';

interface Crumb {
  label: ReactNode;
  to?: string;
}

interface PageHeaderProps {
  title: ReactNode;
  /** Smaller string under the title — IDs, addresses, dates. */
  meta?: ReactNode;
  /** Plain text under the title — descriptive sentence. */
  description?: ReactNode;
  /** Optional crumb trail rendered above the title. */
  breadcrumbs?: Crumb[];
  /** Right-aligned actions — usually <Button>s. */
  actions?: ReactNode;
  className?: string;
}

// PageHeader is the canonical top-of-page block: optional breadcrumbs,
// title, optional one-line meta, and a row of actions on the right.
export function PageHeader({
  title,
  meta,
  description,
  breadcrumbs,
  actions,
  className,
}: PageHeaderProps) {
  return (
    <header className={cn('flex flex-col gap-2', className)}>
      {breadcrumbs && breadcrumbs.length > 0 ? (
        <nav
          aria-label="Breadcrumb"
          className="flex items-center gap-1.5 text-xs text-[var(--color-muted-fg)]"
        >
          {breadcrumbs.map((c, i) => {
            const last = i === breadcrumbs.length - 1;
            return (
              <span key={i} className="flex items-center gap-1.5">
                {c.to && !last ? (
                  <Link to={c.to} className="hover:text-[var(--color-app-fg)]">
                    {c.label}
                  </Link>
                ) : (
                  <span className={last ? 'text-[var(--color-app-fg)]' : undefined}>
                    {c.label}
                  </span>
                )}
                {!last ? (
                  <ChevronRight
                    size={12}
                    aria-hidden="true"
                    className="text-[var(--color-fg-faint)]"
                  />
                ) : null}
              </span>
            );
          })}
        </nav>
      ) : null}
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <h1 className="truncate text-3xl font-semibold tracking-tight text-[var(--color-app-fg)]">
            {title}
          </h1>
          {meta ? (
            <div className="mt-1 font-mono text-[12px] text-[var(--color-fg-faint)]">{meta}</div>
          ) : null}
          {description ? (
            <p className="mt-1.5 text-sm text-[var(--color-muted-fg)]">{description}</p>
          ) : null}
        </div>
        {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
      </div>
    </header>
  );
}
