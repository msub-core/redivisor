import { lazy, type ReactElement, Suspense } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom';

import { AppShell } from '@/components/layout/AppShell';
import { useAuth } from '@/lib/auth';

// Each route page is wrapped in React.lazy so its bundle splits out
// of the entry chunk. The transient `.then((m) => ({ default: ... }))`
// adapts our named exports to React.lazy's "default export" contract
// without touching every page file.
const HomePage = lazy(() => import('@/routes/HomePage').then((m) => ({ default: m.HomePage })));
const InstancesPage = lazy(() =>
  import('@/routes/InstancesPage').then((m) => ({ default: m.InstancesPage })),
);
const InstanceDetailPage = lazy(() =>
  import('@/routes/InstanceDetailPage').then((m) => ({ default: m.InstanceDetailPage })),
);
const BackupsPage = lazy(() =>
  import('@/routes/BackupsPage').then((m) => ({ default: m.BackupsPage })),
);
const BackupDetailPage = lazy(() =>
  import('@/routes/BackupDetailPage').then((m) => ({ default: m.BackupDetailPage })),
);
const SettingsPage = lazy(() =>
  import('@/routes/SettingsPage').then((m) => ({ default: m.SettingsPage })),
);
const LoginPage = lazy(() => import('@/routes/LoginPage').then((m) => ({ default: m.LoginPage })));
const SetupWizard = lazy(() =>
  import('@/routes/SetupWizard').then((m) => ({ default: m.SetupWizard })),
);
const NotFoundPage = lazy(() =>
  import('@/routes/NotFoundPage').then((m) => ({ default: m.NotFoundPage })),
);

export function AppRouter() {
  const auth = useAuth();
  const location = useLocation();

  // Don't render anything (other than the bootstrap check itself) until
  // we know what the auth state is. A brief blank screen on first paint
  // is friendlier than a flash of /login -> /setup -> /.
  if (auth.bootstrapComplete === undefined) {
    return <SplashScreen />;
  }

  return (
    <Suspense fallback={<SplashScreen />}>
      {auth.bootstrapComplete ? (
        <Routes>
          <Route path="/setup" element={<Navigate to="/login" replace />} />
          <Route path="/login" element={<LoginPage />} />
          <Route element={<RequireAuth />}>
            <Route element={<AppShell />}>
              <Route index element={<HomePage />} />
              <Route path="instances" element={<InstancesPage />} />
              <Route path="instances/:id" element={<InstanceDetailPage />} />
              <Route path="backups" element={<BackupsPage />} />
              <Route path="backups/:id" element={<BackupDetailPage />} />
              <Route path="settings" element={<SettingsPage />} />
              <Route path="*" element={<NotFoundPage />} />
            </Route>
          </Route>
        </Routes>
      ) : (
        <Routes>
          <Route path="/setup" element={<SetupWizard />} />
          <Route path="*" element={<Navigate to="/setup" replace state={{ from: location }} />} />
        </Routes>
      )}
    </Suspense>
  );
}

// RequireAuth gates the protected app shell. Unauthenticated callers
// are redirected to /login; the auth state takes one extra tick to
// resolve after a fresh bootstrap, so we splash during that window.
function RequireAuth(): ReactElement {
  const auth = useAuth();

  if (auth.isLoading) {
    return <SplashScreen />;
  }
  if (!auth.user) {
    return <Navigate to="/login" replace />;
  }
  // The matched child route (AppShell + its grandchild) renders via
  // <Outlet />.
  return <Outlet />;
}

function SplashScreen() {
  const { t } = useTranslation();
  return (
    <div className="grid min-h-full place-items-center text-sm text-[var(--color-muted-fg)]">
      {t('common.loading')}
    </div>
  );
}
