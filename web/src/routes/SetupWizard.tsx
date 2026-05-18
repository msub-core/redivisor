import { useMutation } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { FormProvider, useFormContext } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { TimezonePicker } from '@/components/features/TimezonePicker';
import { Button } from '@/components/ui/Button';
import { Callout } from '@/components/ui/Callout';
import { Checkbox } from '@/components/ui/Checkbox';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Listbox, type ListboxOption } from '@/components/ui/Listbox';
import { PasswordInput } from '@/components/ui/PasswordInput';
import { Stepper } from '@/components/ui/Stepper';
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
        // passwordConfirm is intentionally excluded from the gate —
        // the user chose to defer match validation to the submit click
        // so the Submit button stays enabled and the mismatch error
        // only appears after they've explicitly tried to finish.
        const emailOk = !values.email?.trim() || /.+@.+\..+/.test(values.email.trim());
        return (
          values.displayName.trim().length > 0 &&
          USERNAME_PATTERN.test(values.username.trim()) &&
          emailOk &&
          values.password.length >= 8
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

  const stepLabels = steps.map((k) => t(`setup.steps.${k}`));

  return (
    <FormProvider {...form}>
      <div className="flex min-h-full flex-col">
        <WizardHeader />

        <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-7 px-6 py-12">
          {done ? (
            <DonePanel onSkip={() => navigate('/login', { replace: true })} />
          ) : (
            <form onSubmit={onSubmit} className="flex flex-col gap-7" noValidate>
              <Stepper steps={stepLabels} current={step} />

              {currentKey === 'token' && <TokenStep />}
              {currentKey === 'preferences' && <PreferencesStep />}
              {currentKey === 'master_key' && <MasterKeyStep />}
              {currentKey === 'account' && <AccountStep />}

              <div className="flex items-center justify-between gap-3 pt-2">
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
        </main>
      </div>
    </FormProvider>
  );
}

// --- header ----------------------------------------------------------

function WizardHeader() {
  return (
    <header className="flex items-baseline gap-2 border-b border-[var(--color-border)] px-6 py-3.5">
      <span className="text-base font-semibold tracking-tight text-[var(--color-app-fg)]">
        Redivisor
      </span>
      <span className="font-mono text-xs text-[var(--color-fg-faint)]">
        {import.meta.env.VITE_APP_VERSION}
      </span>
    </header>
  );
}

// --- step components -------------------------------------------------

function TokenStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();
  return (
    <div className="flex flex-col gap-5">
      <Heading title={t('setup.token.title')} body={t('setup.token.body')} />
      <Field label={t('setup.token.label')} error={fieldError(form.formState.errors.token, t)}>
        <Input
          autoFocus
          spellCheck={false}
          autoComplete="off"
          placeholder={t('setup.token.placeholder')}
          mono
          {...form.register('token')}
        />
      </Field>
      <Callout tone="info">{t('setup.token.hint')}</Callout>
    </div>
  );
}

function PreferencesStep() {
  const { t, i18n } = useTranslation();
  const form = useFormContext<SetupValues>();
  const locale = form.watch('locale');
  const timezone = form.watch('timezone');

  const localeOptions: ListboxOption<Locale>[] = SUPPORTED_LOCALES.map((loc) => ({
    value: loc,
    label: t(`language.${loc}`),
  }));

  return (
    <div className="flex flex-col gap-5">
      <Heading title={t('setup.preferences.title')} body={t('setup.preferences.body')} />
      <Field label={t('setup.preferences.locale')}>
        <Listbox<Locale>
          value={locale}
          onChange={(next) => {
            form.setValue('locale', next, { shouldDirty: true });
            void i18n.changeLanguage(next);
          }}
          options={localeOptions}
          ariaLabel={t('setup.preferences.locale')}
        />
      </Field>
      <Field label={t('setup.preferences.timezone')} hint={t('setup.preferences.timezone_hint')}>
        <TimezonePicker
          value={timezone}
          onChange={(next) => form.setValue('timezone', next, { shouldDirty: true })}
          ariaLabel={t('setup.preferences.timezone')}
        />
      </Field>
    </div>
  );
}

function MasterKeyStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();
  return (
    <div className="flex flex-col gap-5">
      <Heading title={t('setup.master_key.title')} body={t('setup.master_key.body')} />
      <Callout tone="info" title={t('setup.master_key.where_title')}>
        {t('setup.master_key.where_body')}
      </Callout>
      <Callout tone="warning">{t('setup.master_key.warning')}</Callout>
      <Checkbox
        label={t('setup.master_key.acknowledge')}
        {...form.register('masterKeyAck')}
      />
    </div>
  );
}

function AccountStep() {
  const { t } = useTranslation();
  const form = useFormContext<SetupValues>();

  // The confirm field only reveals validation errors after the user
  // has explicitly attempted to submit — they asked for the typing
  // experience to stay quiet until they say "done".
  const showConfirmError = form.formState.isSubmitted;

  // And focusing the confirm field clears it: re-entry is forced
  // instead of edit-in-place, so the second password is always typed
  // from scratch and matches deliberately.
  const handleConfirmFocus = () => {
    form.setValue('passwordConfirm', '', { shouldValidate: false, shouldDirty: false });
  };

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
        hint={t('setup.account.username_hint')}
        error={fieldError(form.formState.errors.username, t)}
      >
        <Input
          autoComplete="username"
          spellCheck={false}
          placeholder={t('setup.account.username_placeholder')}
          mono
          {...form.register('username')}
        />
      </Field>
      <Field
        label={t('setup.account.email_optional')}
        error={fieldError(form.formState.errors.email, t)}
      >
        <Input type="email" autoComplete="email" {...form.register('email')} />
      </Field>
      <Field
        label={t('setup.account.password')}
        hint={t('setup.account.password_hint')}
        error={fieldError(form.formState.errors.password, t)}
      >
        <PasswordInput
          autoComplete="new-password"
          minLength={8}
          {...form.register('password')}
        />
      </Field>
      <Field
        label={t('setup.account.password_confirm')}
        error={showConfirmError ? fieldError(form.formState.errors.passwordConfirm, t) : undefined}
      >
        <Input
          type="password"
          autoComplete="new-password"
          minLength={8}
          {...form.register('passwordConfirm')}
          onFocus={handleConfirmFocus}
        />
      </Field>
    </div>
  );
}

function DonePanel({ onSkip }: { onSkip: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-5">
      <Heading title={t('setup.done.title')} body={t('setup.done.body')} />
      <div className="flex justify-end">
        <Button onClick={onSkip}>{t('setup.done.manual')}</Button>
      </div>
    </div>
  );
}

// --- shared atoms ----------------------------------------------------

function Heading({ title, body }: { title: string; body: string }) {
  return (
    <div className="flex flex-col gap-1.5">
      <h2 className="text-2xl font-semibold tracking-tight text-[var(--color-app-fg)]">{title}</h2>
      <p className="text-sm text-[var(--color-muted-fg)]">{body}</p>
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
