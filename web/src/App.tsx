import { AuthProvider } from '@/lib/auth';
import { AppRouter } from '@/routes/_router';

export function App() {
  return (
    <AuthProvider>
      <AppRouter />
    </AuthProvider>
  );
}
