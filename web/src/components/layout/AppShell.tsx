import { useTranslation } from 'react-i18next';
import { NavLink, Outlet } from 'react-router-dom';

import { LocaleSwitcher } from '@/components/features/LocaleSwitcher';
import { useAuth } from '@/lib/auth';

// AppShell is the persistent chrome: a left sidebar with navigation,
// a top bar with locale + user menu, and an <Outlet /> for the routed
// page body.
export function AppShell() {
  const { t } = useTranslation();
  const auth = useAuth();

  return (
    <div className="grid min-h-full grid-cols-[16rem_1fr] grid-rows-[3.5rem_1fr]">
      <header className="col-span-2 flex items-center justify-between border-b border-[var(--color-border)] bg-[var(--color-surface)] px-6">
        <div className="flex items-baseline gap-3">
          <span className="text-lg font-semibold tracking-tight">{t('app.name')}</span>
          <span className="text-sm text-[var(--color-muted-fg)]">{t('app.tagline')}</span>
        </div>
        <div className="flex items-center gap-4">
          <LocaleSwitcher />
          {auth.user && (
            <UserMenu name={auth.user.display_name} onLogout={() => void auth.logout()} />
          )}
        </div>
      </header>

      <nav className="row-start-2 border-r border-[var(--color-border)] bg-[var(--color-surface)] px-3 py-4">
        <ul className="flex flex-col gap-1 text-sm">
          <NavItem to="/" label={t('nav.dashboard')} end />
          <NavItem to="/instances" label={t('nav.instances')} />
          <NavItem to="/backups" label={t('nav.backups')} />
        </ul>
      </nav>

      <main className="row-start-2 overflow-auto px-8 py-8">
        <Outlet />
      </main>
    </div>
  );
}

function UserMenu({ name, onLogout }: { name: string; onLogout: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-3 text-sm">
      <div className="flex flex-col items-end leading-tight">
        <span className="text-[10px] tracking-wider text-[var(--color-muted-fg)] uppercase">
          {t('user.menu.signed_in_as')}
        </span>
        <span className="text-[var(--color-app-fg)]">{name}</span>
      </div>
      <button
        type="button"
        onClick={onLogout}
        className="rounded-md border border-[var(--color-border)] bg-transparent px-3 py-1.5 text-xs text-[var(--color-app-fg)] transition-colors hover:bg-[var(--color-muted)]"
      >
        {t('user.menu.logout')}
      </button>
    </div>
  );
}

function NavItem({ to, label, end }: { to: string; label: string; end?: boolean }) {
  return (
    <li>
      <NavLink
        to={to}
        end={end}
        className={({ isActive }) =>
          [
            'block rounded-md px-3 py-2 transition-colors',
            isActive
              ? 'bg-[var(--color-accent)] text-[var(--color-accent-fg)]'
              : 'text-[var(--color-app-fg)] hover:bg-[var(--color-muted)]',
          ].join(' ')
        }
      >
        {label}
      </NavLink>
    </li>
  );
}
