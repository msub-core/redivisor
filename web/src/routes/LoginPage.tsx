import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { LocaleSwitcher } from '@/components/features/LocaleSwitcher';
import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { PasswordInput } from '@/components/ui/PasswordInput';
import { useAuth } from '@/lib/auth';
import { applyApiErrors } from '@/lib/forms/applyApiErrors';
import { fieldError } from '@/lib/forms/fieldError';
import { useZodForm } from '@/lib/forms/useZodForm';

import { loginSchema } from './LoginPage.schema';

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useAuth();

  const form = useZodForm(loginSchema, {
    defaultValues: { identifier: '', password: '' },
  });

  // auth.login() is itself a mutation; the QueryClient default
  // `mutations.onError` already surfaces a toast for the network/HTTP
  // failure. We just need to wire any field-level details and keep the
  // submit-button loading state derived from form.formState.
  const onSubmit = form.handleSubmit(async (values) => {
    try {
      await auth.login({ identifier: values.identifier.trim(), password: values.password });
      navigate('/', { replace: true });
    } catch (err) {
      applyApiErrors(form, err);
    }
  });

  return (
    <div className="flex min-h-full flex-col">
      <header className="flex items-center justify-between border-b border-[var(--color-border)] px-6 py-3.5">
        <div className="flex items-baseline gap-2">
          <span className="text-base font-semibold tracking-tight text-[var(--color-app-fg)]">
            Redivisor
          </span>
          <span className="font-mono text-xs text-[var(--color-fg-faint)]">
            {import.meta.env.VITE_APP_VERSION}
          </span>
        </div>
        <LocaleSwitcher />
      </header>

      <main className="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center gap-7 px-6 py-12">
        <div className="flex flex-col gap-1.5">
          <h1 className="text-2xl font-semibold tracking-tight text-[var(--color-app-fg)]">
            {t('login.title')}
          </h1>
          <p className="text-sm text-[var(--color-muted-fg)]">{t('login.subtitle')}</p>
        </div>

        <form onSubmit={onSubmit} className="flex flex-col gap-4">
          <Field
            label={t('login.identifier')}
            error={fieldError(form.formState.errors.identifier, t)}
          >
            <Input
              type="text"
              autoFocus
              autoComplete="username"
              spellCheck={false}
              {...form.register('identifier')}
            />
          </Field>

          <Field
            label={t('login.password')}
            error={fieldError(form.formState.errors.password, t)}
          >
            <PasswordInput
              autoComplete="current-password"
              {...form.register('password')}
            />
          </Field>

          <Button type="submit" loading={form.formState.isSubmitting} className="mt-2 w-full">
            {form.formState.isSubmitting ? t('login.submitting') : t('login.submit')}
          </Button>
        </form>
      </main>
    </div>
  );
}
