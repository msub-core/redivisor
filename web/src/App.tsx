import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom';

import { AppShell } from '@/components/layout/AppShell';
import { AuthProvider, useAuth } from '@/lib/auth';
import { BackupDetailPage } from '@/routes/BackupDetailPage';
import { BackupsPage } from '@/routes/BackupsPage';
import { HomePage } from '@/routes/HomePage';
import { InstanceDetailPage } from '@/routes/InstanceDetailPage';
import { InstancesPage } from '@/routes/InstancesPage';
import { LoginPage } from '@/routes/LoginPage';
import { NotFoundPage } from '@/routes/NotFoundPage';
import { SetupWizard } from '@/routes/SetupWizard';

export function App() {
  return (
    <AuthProvider>
      <AppRoutes />
    </AuthProvider>
  );
}

function AppRoutes() {
  const auth = useAuth();
  const location = useLocation();

  // Don't render anything (other than the bootstrap check itself) until
  // we know what the auth state is. A brief blank screen on first paint
  // is friendlier than a flash of /login → /setup → /.
  if (auth.bootstrapComplete === undefined) {
    return <SplashScreen />;
  }

  // Bootstrap not complete → only /setup is reachable.
  if (!auth.bootstrapComplete) {
    return (
      <Routes>
        <Route path="/setup" element={<SetupWizard />} />
        <Route path="*" element={<Navigate to="/setup" replace state={{ from: location }} />} />
      </Routes>
    );
  }

  // Bootstrap complete: route between login + the protected app shell.
  return (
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
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Route>
    </Routes>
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
