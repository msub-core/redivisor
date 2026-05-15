import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { LocaleSwitcher } from '@/components/features/LocaleSwitcher';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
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

        <Card className="mt-6">
          <form onSubmit={handleSubmit} className="flex flex-col gap-4">
            <h2 className="text-base font-semibold">{t('login.title')}</h2>

            <Field label={t('login.email')}>
              <Input
                type="email"
                required
                autoFocus
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </Field>

            <Field label={t('login.password')}>
              <Input
                type="password"
                required
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </Field>

            {error && (
              <p className="text-sm text-[var(--color-danger)]" role="alert">
                {error}
              </p>
            )}

            <Button type="submit" loading={submitting} className="mt-2 w-full">
              {submitting ? t('login.submitting') : t('login.submit')}
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
