import { useMutation } from '@tanstack/react-query';
import { ChevronRight } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { FormProvider, useFormContext } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { TimezonePicker } from '@/components/features/TimezonePicker';
import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { api, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { applyApiErrors } from '@/lib/forms/applyApiErrors';
import { fieldError } from '@/lib/forms/fieldError';
import { useZodForm } from '@/lib/forms/useZodForm';
import { type Locale, SUPPORTED_LOCALES } from '@/lib/i18n';

import { setupSchema, type SetupValues } from './SetupWizard.schema';

// StepKey identifies each wizard panel. The visible step list is built
// from this set dynamically — when the backend tells us the setup token
// is not required (loopback / docker-compose access), the 'token' entry
// is filtered out before render.
type StepKey = 'token' | 'preferences' | 'master_key' | 'account';

const ALL_STEPS: readonly StepKey[] = ['token', 'preferences', 'master_key', 'account'] as const;

// Field groups that each step trigger()s on "Next" — keeps step gating
// honest without forcing the full schema to validate prematurely.
const STEP_FIELDS: Record<StepKey, (keyof SetupValues)[]> = {
  token: ['token'],
  preferences: ['locale', 'timezone'],
  master_key: ['masterKeyAck'],
  account: ['displayName', 'username', 'email', 'password', 'passwordConfirm'],
};

// Mirror of the backend username pattern so the wizard's local
// canAdvance check matches the schema's full validation.
const USERNAME_PATTERN = /^[A-Za-z0-9._-]{3,32}$/;

export function SetupWizard() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const auth = useAuth();

  const form = useZodForm(setupSchema, {
    mode: 'onTouched',
    defaultValues: {
      token: '',
      locale: ((i18n.resolvedLanguage as Locale) ?? 'en') as Locale,
      timezone: detectTimezone(),
      masterKeyAck: false,
      displayName: '',
      username: '',
      email: '',
      password: '',
      passwordConfirm: '',
    },
  });

  const [step, setStep] = useState(1);
  const [done, setDone] = useState(false);

  // Drop the token step entirely when the backend says the request is
  // exempt (loopback). While `setupTokenRequired` is undefined (first
  // render before the status query resolves) we conservatively assume
  // it's required so the wizard never silently skips it.
  const steps = useMemo<StepKey[]>(
    () => ALL_STEPS.filter((key) => key !== 'token' || auth.setupTokenRequired !== false),
    [auth.setupTokenRequired],
  );
  const stepCount = steps.length;
  const currentKey: StepKey = steps[Math.min(step, stepCount) - 1] ?? steps[0] ?? 'preferences';

  // Once the wizard finishes the bootstrap state flips; the parent
  // router will swap us out. Until then, redirect immediately if a
  // session is already established (e.g. operator opened /setup
  // after the fact).
  useEffect(() => {
    if (auth.bootstrapComplete && !done) {
      navigate('/login', { replace: true });
    }
  }, [auth.bootstrapComplete, done, navigate]);

  // Keep `step` within range when the step list shrinks mid-flow (e.g.
  // the token step disappears after the status query resolves).
  useEffect(() => {
    if (step > stepCount) setStep(stepCount);
  }, [step, stepCount]);

  const values = form.watch();
  const canAdvance = useMemo(() => {
    switch (currentKey) {
      case 'token':
        return values.token.trim().length > 0;
      case 'preferences':
        return true; // both fields have sensible defaults
      case 'master_key':
        return values.masterKeyAck;
      case 'account': {
        const emailOk = !values.email?.trim() || /.+@.+\..+/.test(values.email.trim());
        return (
          values.displayName.trim().length > 0 &&
          USERNAME_PATTERN.test(values.username.trim()) &&
          emailOk &&
          values.password.length >= 8 &&
          values.password === values.passwordConfirm
        );
      }
      default:
        return false;
    }
  }, [currentKey, values]);

  const mutation = useMutation({
    mutationFn: (v: SetupValues) => {
      const trimmedToken = v.token.trim();
      const trimmedEmail = v.email?.trim() ?? '';
      return api.setup.complete({
        username: v.username.trim(),
        display_name: v.displayName.trim(),
        password: v.password,
        ...(trimmedEmail ? { email: trimmedEmail } : {}),
        ...(trimmedToken ? { token: trimmedToken } : {}),
        locale: v.locale,
        ...(v.timezone.trim() ? { timezone: v.timezone.trim() } : {}),
      });
    },
    onSuccess: async () => {
      const v = form.getValues();
      void i18n.changeLanguage(v.locale);
      await auth.refresh();
      setDone(true);
      // Hand off to the login screen after a short moment so the
      // success state is visible.
      setTimeout(() => navigate('/login', { replace: true }), 1200);
    },
    onError: (err) => {
      applyApiErrors(form, err);
      if (err instanceof ApiError && err.code === 'invalid_token') {
        form.setError('token', { message: 'errors.invalid_token' });
        setStep(1);
      }
    },
  });

  const goNext = async () => {
    const valid = await form.trigger(STEP_FIELDS[currentKey]);
    if (valid) setStep((s) => Math.min(stepCount, s + 1));
  };

  const goBack = () => setStep((s) => Math.max(1, s - 1));

  const onSubmit = form.handleSubmit((v) => mutation.mutate(v));

  return (
    <FormProvider {...form}>
      <div className="mx-auto flex min-h-full max-w-2xl flex-col gap-6 px-6 py-12">
        <header>
          <h1 className="text-2xl font-semibold tracking-tight">{t('setup.title')}</h1>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('setup.subtitle')}</p>
        </header>

        <Stepper steps={steps} current={step} />

        {done ? (
          <DonePanel onSkip={() => navigate('/login', { replace: true })} />
        ) : (
          <form
            onSubmit={onSubmit}
            className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6 shadow-sm"
          >
            {currentKey === 'token' && <TokenStep />}
            {currentKey === 'preferences' && <PreferencesStep />}
            {currentKey === 'master_key' && <MasterKeyStep />}
            {currentKey === 'account' && <AccountStep />}

            <div className="mt-6 flex items-center justify-between">
              <Button
                variant="secondary"
                onClick={goBack}
                disabled={step === 1 || mutation.isPending}
              >
                {t('common.back')}
              </Button>
              {step < stepCount ? (
                <Button onClick={goNext} disabled={!canAdvance || mutation.isPending}>
                  {t('common.next')}
                </Button>
              ) : (
                <Button type="submit" disabled={!canAdvance} loading={mutation.isPending}>
                  {mutation.isPending ? t('setup.account.submitting') : t('common.submit')}
                </Button>
              )}
            </div>
          </form>
        )}
      </div>
    </FormProvider>
  );
}

// --- step components -------------------------------------------------

function Stepper({ steps, current }: { steps: readonly StepKey[]; current: number }) {
  const { t } = useTranslation();
  const titles = steps.map((k) => t(`setup.steps.${k}`));
  return (
    <ol className="flex items-center gap-2 text-xs text-[var(--color-muted-fg)]">
      {titles.map((label, i) => {
        const n = i + 1;
        const active = n === current;
        const completed = n < current;
        return (
          <li key={label} className="flex items-center gap-2">
            <span
              className={[
                'inline-flex h-6 w-6 items-center justify-center rounded-full border text-[11px] font-semibold',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-fg)]'
                  : completed
                    ? 'border-[var(--color-accent)] text-[var(--color-accent)]'
                    : 'border-[var(--color-border)] text-[var(--color-muted-fg)]',
              ].join(' ')}
            >
              {n}
            </span>
            <span className={active ? 'text-[var(--color-app-fg)]' : ''}>{label}</span>
            {n < titles.length && (
              <ChevronRight size={12} className="mx-1 opacity-50" aria-hidden="true" />
            )}
          </li>
        );
      })}
    </ol>
  );
}

function TokenStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.token.title')} body={t('setup.token.body')} />
      <Field label={t('setup.token.label')} error={fieldError(form.formState.errors.token, t)}>
        <Input
          autoFocus
          spellCheck={false}
          autoComplete="off"
          placeholder={t('setup.token.placeholder')}
          className="font-mono"
          {...form.register('token')}
        />
      </Field>
      <p className="text-xs text-[var(--color-muted-fg)]">{t('setup.token.hint')}</p>
    </div>
  );
}

function PreferencesStep() {
  const { t, i18n } = useTranslation();
  const form = useFormContext<SetupValues>();
  const locale = form.watch('locale');
  const timezone = form.watch('timezone');
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.preferences.title')} body={t('setup.preferences.body')} />
      <Field label={t('setup.preferences.locale')}>
        <select
          value={locale}
          onChange={(e) => {
            const next = e.target.value as Locale;
            form.setValue('locale', next, { shouldDirty: true });
            void i18n.changeLanguage(next);
          }}
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
        >
          {SUPPORTED_LOCALES.map((loc) => (
            <option key={loc} value={loc}>
              {t(`language.${loc}`)}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t('setup.preferences.timezone')}>
        <TimezonePicker
          value={timezone}
          onChange={(next) => form.setValue('timezone', next, { shouldDirty: true })}
          ariaLabel={t('setup.preferences.timezone')}
        />
      </Field>
      <p className="text-xs text-[var(--color-muted-fg)]">{t('setup.preferences.timezone_hint')}</p>
    </div>
  );
}

function MasterKeyStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.master_key.title')} body={t('setup.master_key.body')} />
      <div className="rounded-lg border border-[var(--color-border)] bg-[var(--color-app)] p-4 text-sm">
        <p className="font-medium">{t('setup.master_key.where_title')}</p>
        <p className="mt-1 text-[var(--color-muted-fg)]">{t('setup.master_key.where_body')}</p>
      </div>
      <div className="rounded-lg border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 p-4 text-sm">
        <p className="text-[var(--color-app-fg)]">{t('setup.master_key.warning')}</p>
      </div>
      <label className="flex items-start gap-3 text-sm">
        <input
          type="checkbox"
          {...form.register('masterKeyAck')}
          className="mt-1 h-4 w-4 rounded border-[var(--color-border)] bg-[var(--color-app)] accent-[var(--color-accent)]"
        />
        <span>{t('setup.master_key.acknowledge')}</span>
      </label>
    </div>
  );
}

function AccountStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.account.title')} body={t('setup.account.body')} />
      <Field
        label={t('setup.account.display_name')}
        error={fieldError(form.formState.errors.displayName, t)}
      >
        <Input autoFocus autoComplete="name" {...form.register('displayName')} />
      </Field>
      <Field
        label={t('setup.account.username')}
        error={fieldError(form.formState.errors.username, t)}
      >
        <Input
          autoComplete="username"
          spellCheck={false}
          placeholder={t('setup.account.username_placeholder')}
          {...form.register('username')}
        />
      </Field>
      <p className="-mt-2 text-xs text-[var(--color-muted-fg)]">
        {t('setup.account.username_hint')}
      </p>
      <Field
        label={t('setup.account.email_optional')}
        error={fieldError(form.formState.errors.email, t)}
      >
        <Input type="email" autoComplete="email" {...form.register('email')} />
      </Field>
      <Field
        label={t('setup.account.password')}
        error={fieldError(form.formState.errors.password, t)}
      >
        <Input
          type="password"
          autoComplete="new-password"
          minLength={8}
          {...form.register('password')}
        />
      </Field>
      <p className="-mt-2 text-xs text-[var(--color-muted-fg)]">
        {t('setup.account.password_hint')}
      </p>
      <Field
        label={t('setup.account.password_confirm')}
        error={fieldError(form.formState.errors.passwordConfirm, t)}
      >
        <Input
          type="password"
          autoComplete="new-password"
          minLength={8}
          {...form.register('passwordConfirm')}
        />
      </Field>
    </div>
  );
}

function DonePanel({ onSkip }: { onSkip: () => void }) {
  const { t } = useTranslation();
  return (
    <section className="rounded-xl border border-[var(--color-success)]/40 bg-[var(--color-surface)] p-6 shadow-sm">
      <h2 className="text-lg font-semibold">{t('setup.done.title')}</h2>
      <p className="mt-2 text-sm text-[var(--color-muted-fg)]">{t('setup.done.body')}</p>
      <Button onClick={onSkip} className="mt-4">
        {t('setup.done.manual')}
      </Button>
    </section>
  );
}

// --- shared atoms ----------------------------------------------------

function Heading({ title, body }: { title: string; body: string }) {
  return (
    <div>
      <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
      <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{body}</p>
    </div>
  );
}

// detectTimezone returns the browser's IANA timezone when available.
function detectTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? '';
  } catch {
    return '';
  }
}
