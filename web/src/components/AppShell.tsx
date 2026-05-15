import { NavLink, Outlet } from 'react-router-dom';
import { useTranslation } from 'react-i18next';

import { LocaleSwitcher } from '@/components/LocaleSwitcher';

// AppShell is the persistent chrome: a left sidebar with navigation
// and a top bar with locale switcher. Routes render inside <Outlet />.
export function AppShell() {
  const { t } = useTranslation();

  return (
    <div className="grid min-h-full grid-cols-[16rem_1fr] grid-rows-[3.5rem_1fr]">
      <header className="col-span-2 flex items-center justify-between border-b border-[var(--color-border)] bg-[var(--color-surface)] px-6">
        <div className="flex items-baseline gap-3">
          <span className="text-lg font-semibold tracking-tight">
            {t('app.name')}
          </span>
          <span className="text-sm text-[var(--color-muted-fg)]">
            {t('app.tagline')}
          </span>
        </div>
        <LocaleSwitcher />
      </header>

      <nav className="row-start-2 border-r border-[var(--color-border)] bg-[var(--color-surface)] px-3 py-4">
        <ul className="flex flex-col gap-1 text-sm">
          <NavItem to="/" label={t('nav.dashboard')} end />
          <NavItem to="/instances" label={t('nav.instances')} disabled />
          <NavItem to="/backups" label={t('nav.backups')} disabled />
        </ul>
      </nav>

      <main className="row-start-2 overflow-auto px-8 py-8">
        <Outlet />
      </main>
    </div>
  );
}

function NavItem({
  to,
  label,
  end,
  disabled,
}: {
  to: string;
  label: string;
  end?: boolean;
  disabled?: boolean;
}) {
  if (disabled) {
    return (
      <li>
        <span
          aria-disabled
          className="block cursor-not-allowed rounded-md px-3 py-2 text-[var(--color-muted-fg)] opacity-60"
        >
          {label}
        </span>
      </li>
    );
  }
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
              : 'hover:bg-[var(--color-muted)]',
          ].join(' ')
        }
      >
        {label}
      </NavLink>
    </li>
  );
}
