import { useQuery } from '@tanstack/react-query';
import { ChevronUp, LogOut, type LucideIcon,Settings } from 'lucide-react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { NavLink, Outlet } from 'react-router-dom';

import { api, type ApiError, type BackupRun, type Instance, qk } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { cn } from '@/lib/cn';

// AppShell is the persistent chrome for the authenticated app: a
// fixed-width sidebar with the navigation and the user menu, a short
// top bar reserved for breadcrumbs / page-level actions, and the
// routed page body underneath.
export function AppShell() {
  return (
    <div className="grid min-h-full grid-cols-[13rem_1fr]">
      <Sidebar />
      <div className="flex min-w-0 flex-col">
        <Topbar />
        <main className="flex-1 overflow-auto px-7 py-7">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

// --- sidebar --------------------------------------------------------

function Sidebar() {
  const { t } = useTranslation();
  // Counts power the small badge next to each nav item. We share the
  // same query keys as the routes that own these reads, so navigating
  // away and back never refetches just to redraw the sidebar.
  const instancesQ = useQuery<Instance[], ApiError>({
    queryKey: qk.instances.list(),
    queryFn: api.instances.list,
  });
  const backupsQ = useQuery<BackupRun[], ApiError>({
    queryKey: qk.backups.list(),
    queryFn: () => api.backups.list({ limit: 100 }),
  });

  return (
    <aside className="flex flex-col gap-6 border-r border-[var(--color-border)] bg-[var(--color-app)] p-3">
      <SidebarBrand />

      <nav className="flex flex-col gap-1">
        <SidebarGroupLabel>{t('nav.section.workspace')}</SidebarGroupLabel>
        <SidebarItem to="/" label={t('nav.dashboard')} end />
        <SidebarItem to="/instances" label={t('nav.instances')} count={instancesQ.data?.length} />
        <SidebarItem to="/backups" label={t('nav.backups')} count={backupsQ.data?.length} />
      </nav>

      <div className="mt-auto flex flex-col gap-2">
        <nav className="flex flex-col gap-1">
          <SidebarItem to="/settings" label={t('nav.settings')} icon={Settings} />
        </nav>
        <SidebarUserMenu />
      </div>
    </aside>
  );
}

function SidebarBrand() {
  return (
    <div className="flex flex-col gap-0.5 px-2 pt-1">
      <span className="text-lg font-semibold tracking-tight text-[var(--color-app-fg)]">
        Redivisor
      </span>
      <span className="font-mono text-[11px] text-[var(--color-fg-faint)]">
        {import.meta.env.VITE_APP_VERSION}
      </span>
    </div>
  );
}

function SidebarGroupLabel({ children }: { children: ReactNode }) {
  return (
    <div className="px-2 pb-1 text-[10px] font-medium tracking-wider text-[var(--color-fg-faint)] uppercase">
      {children}
    </div>
  );
}

function SidebarItem({
  to,
  label,
  end,
  count,
  icon: Icon,
}: {
  to: string;
  label: string;
  end?: boolean;
  count?: number;
  /** Optional leading icon; when provided it replaces the default dot indicator. */
  icon?: LucideIcon;
}) {
  return (
    <NavLink
      to={to}
      end={end}
      className={({ isActive }) =>
        cn(
          'flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm transition-colors',
          isActive
            ? 'bg-[var(--color-muted)] text-[var(--color-app-fg)]'
            : 'text-[var(--color-muted-fg)] hover:bg-[var(--color-muted)] hover:text-[var(--color-app-fg)]',
        )
      }
    >
      {({ isActive }) => (
        <>
          {Icon ? (
            <Icon
              size={14}
              aria-hidden
              className={cn(
                'shrink-0',
                isActive ? 'text-[var(--color-app-fg)]' : 'text-[var(--color-fg-faint)]',
              )}
            />
          ) : (
            <span
              aria-hidden
              className={cn(
                'h-1.5 w-1.5 shrink-0 rounded-full',
                isActive ? 'bg-[var(--color-accent)]' : 'bg-[var(--color-fg-faint)]',
              )}
            />
          )}
          <span className="min-w-0 flex-1 truncate">{label}</span>
          {typeof count === 'number' ? (
            <span className="font-mono text-[11px] text-[var(--color-fg-faint)] tabular-nums">
              {count}
            </span>
          ) : null}
        </>
      )}
    </NavLink>
  );
}

// --- sidebar user menu ----------------------------------------------

function SidebarUserMenu() {
  const { t } = useTranslation();
  const auth = useAuth();
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', onPointer);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onPointer);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  if (!auth.user) return null;
  const initial = (auth.user.display_name || auth.user.username || '?').charAt(0).toUpperCase();

  return (
    <div ref={wrapRef} className="relative">
      {open ? (
        <div
          role="menu"
          className="absolute right-0 bottom-full left-0 mb-2 flex flex-col gap-2 rounded-md border border-[var(--color-border-strong)] bg-[var(--color-surface)] p-2 shadow-lg"
        >
          <div className="px-2 pt-1">
            <div className="truncate text-sm font-medium text-[var(--color-app-fg)]">
              {auth.user.display_name}
            </div>
            <div className="truncate font-mono text-[11px] text-[var(--color-fg-faint)]">
              {auth.user.username}
            </div>
          </div>
          <div className="border-t border-[var(--color-border)]" />
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              void auth.logout();
            }}
            className="flex items-center gap-2 rounded px-2 py-1.5 text-left text-sm text-[var(--color-app-fg)] transition-colors hover:bg-[var(--color-muted)]"
          >
            <LogOut size={14} aria-hidden />
            {t('user.menu.logout')}
          </button>
        </div>
      ) : null}

      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        className="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-sm text-[var(--color-app-fg)] transition-colors hover:bg-[var(--color-muted)]"
      >
        <span
          aria-hidden
          className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-[var(--color-muted)] text-xs font-semibold text-[var(--color-app-fg)]"
        >
          {initial}
        </span>
        <span className="min-w-0 flex-1 truncate">{auth.user.display_name}</span>
        <ChevronUp
          size={12}
          aria-hidden
          className={cn(
            'shrink-0 text-[var(--color-fg-faint)] transition-transform',
            !open && 'rotate-180',
          )}
        />
      </button>
    </div>
  );
}

// --- topbar ---------------------------------------------------------

// Topbar is intentionally minimal for now — a hairline separator so
// the sidebar and main pane share a consistent visual frame. It will
// host breadcrumbs / page-level actions in a follow-up commit when
// each page's <PageHeader> moves there if we decide a global chrome
// is the right home.
function Topbar() {
  return (
    <header className="h-11 border-b border-[var(--color-border)] bg-[var(--color-app)] px-7" />
  );
}
