import { X } from 'lucide-react';
import { type ReactNode, useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';

import { cn } from '@/lib/cn';

import { IconButton } from './IconButton';

type Width = 'sm' | 'md' | 'lg';

interface DrawerProps {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  /** Smaller sub-line under the title (instance id, timestamp, etc). */
  meta?: ReactNode;
  /** Optional sticky footer (usually action buttons). */
  footer?: ReactNode;
  width?: Width;
  children: ReactNode;
}

const widths: Record<Width, string> = {
  sm: 'w-[min(24rem,calc(100vw-2rem))]',
  md: 'w-[min(28rem,calc(100vw-2rem))]',
  lg: 'w-[min(32rem,calc(100vw-2rem))]',
};

// Drawer is the right-aligned side panel for inspection views — the
// pattern we use for ping results, backup run results, key detail, and
// anything else whose payload is too tall to swell its host card.
//
// Implementation notes:
//   - Native <dialog> gives us focus trap, escape-to-close, and the
//     inert backdrop for free.
//   - The browser centers <dialog> by default; the explicit
//     positioning props (top/right + margin) anchor it to the right
//     edge full-height instead.
//   - max-height/max-width override the user-agent defaults of 90% so
//     we get edge-to-edge height.
export function Drawer({
  open,
  onClose,
  title,
  meta,
  footer,
  width = 'md',
  children,
}: DrawerProps) {
  const ref = useRef<HTMLDialogElement | null>(null);

  useEffect(() => {
    const dlg = ref.current;
    if (!dlg) return;
    if (open && !dlg.open) {
      dlg.showModal();
    } else if (!open && dlg.open) {
      dlg.close();
    }
  }, [open]);

  if (!open) return null;

  return createPortal(
    <dialog
      ref={ref}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === ref.current) {
          onClose();
        }
      }}
      className={cn(
        'fixed top-0 right-0 m-0 max-h-screen h-screen max-w-none p-0',
        'bg-transparent text-[var(--color-app-fg)]',
        'backdrop:bg-black/50 backdrop:backdrop-blur-sm',
        widths[width],
      )}
    >
      <div className="flex h-full flex-col border-l border-[var(--color-border-strong)] bg-[var(--color-surface)] shadow-2xl">
        <div className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--color-border)] px-5 py-3.5">
          <div className="min-w-0">
            <div className="truncate text-sm font-semibold tracking-tight text-[var(--color-app-fg)]">
              {title}
            </div>
            {meta ? (
              <div className="mt-0.5 truncate font-mono text-[11px] text-[var(--color-fg-faint)]">
                {meta}
              </div>
            ) : null}
          </div>
          <IconButton onClick={onClose} aria-label="Close" size="sm">
            <X size={14} aria-hidden="true" />
          </IconButton>
        </div>

        <div className="flex-1 overflow-y-auto px-5 py-4 text-sm">{children}</div>

        {footer ? (
          <div className="shrink-0 border-t border-[var(--color-border)] bg-[var(--color-surface-2)] px-5 py-3">
            {footer}
          </div>
        ) : null}
      </div>
    </dialog>,
    document.body,
  );
}

// DrawerSection groups related fields inside a drawer body.
export function DrawerSection({
  title,
  children,
  className,
}: {
  title?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn('mb-5 last:mb-0', className)}>
      {title ? (
        <h4 className="mb-2 text-[10px] font-medium tracking-wider text-[var(--color-fg-faint)] uppercase">
          {title}
        </h4>
      ) : null}
      {children}
    </section>
  );
}

// DrawerKV renders a 2-column key/value list — the dominant shape for
// drawer payloads (INFO output, backup metadata, key detail headers).
export function DrawerKV({
  rows,
}: {
  rows: Array<[label: ReactNode, value: ReactNode]>;
}) {
  return (
    <dl className="grid grid-cols-[10rem_1fr] gap-y-2 text-sm">
      {rows.map(([label, value], i) => (
        <div key={i} className="contents">
          <dt className="text-[var(--color-muted-fg)]">{label}</dt>
          <dd className="font-mono text-xs break-all text-[var(--color-app-fg)]">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
