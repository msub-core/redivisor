import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { LocaleSwitcher } from '@/components/features/LocaleSwitcher';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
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
    <div className="grid min-h-full place-items-center px-6 py-12">
      <div className="w-full max-w-sm">
        <div className="flex items-baseline justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t('app.name')}</h1>
          <LocaleSwitcher />
        </div>
        <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('login.subtitle')}</p>

        <Card className="mt-6">
          <form onSubmit={onSubmit} className="flex flex-col gap-4">
            <h2 className="text-base font-semibold">{t('login.title')}</h2>

            <Field
              label={t('login.identifier')}
              error={fieldError(form.formState.errors.identifier, t)}
            >
              <Input
                type="text"
                autoFocus
                autoComplete="username"
                spellCheck={false}
                placeholder={t('login.identifier_placeholder')}
                {...form.register('identifier')}
              />
            </Field>

            <Field
              label={t('login.password')}
              error={fieldError(form.formState.errors.password, t)}
            >
              <Input
                type="password"
                autoComplete="current-password"
                {...form.register('password')}
              />
            </Field>

            <Button type="submit" loading={form.formState.isSubmitting} className="mt-2 w-full">
              {form.formState.isSubmitting ? t('login.submitting') : t('login.submit')}
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
