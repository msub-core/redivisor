import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { LocaleSwitcher } from '@/components/features/LocaleSwitcher';
import { ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth';

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useAuth();

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      await auth.login({ email: email.trim(), password });
      navigate('/', { replace: true });
    } catch (err) {
      if (err instanceof ApiError) {
        setError(
          err.code === 'bad_credentials'
            ? t('login.error.bad_credentials')
            : t('login.error.generic'),
        );
      } else {
        setError(t('login.error.network'));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid min-h-full place-items-center px-6 py-12">
      <div className="w-full max-w-sm">
        <div className="flex items-baseline justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t('app.name')}</h1>
          <LocaleSwitcher />
        </div>
        <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('login.subtitle')}</p>

        <form
          onSubmit={handleSubmit}
          className="mt-6 flex flex-col gap-4 rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6 shadow-sm"
        >
          <h2 className="text-base font-semibold">{t('login.title')}</h2>

          <label className="flex flex-col gap-1.5 text-sm">
            <span className="text-[var(--color-muted-fg)]">{t('login.email')}</span>
            <input
              type="email"
              required
              autoFocus
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
            />
          </label>

          <label className="flex flex-col gap-1.5 text-sm">
            <span className="text-[var(--color-muted-fg)]">{t('login.password')}</span>
            <input
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
            />
          </label>

          {error && (
            <p className="text-sm text-[var(--color-danger)]" role="alert">
              {error}
            </p>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="mt-2 rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            {submitting ? t('login.submitting') : t('login.submit')}
          </button>
        </form>
      </div>
    </div>
  );
}
