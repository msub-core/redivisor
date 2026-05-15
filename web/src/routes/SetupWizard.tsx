import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { api, ApiError, type CompleteSetupRequest } from '@/lib/api';
import { useAuth } from '@/lib/auth';
import { SUPPORTED_LOCALES, type Locale } from '@/lib/i18n';

// Step indices map 1:1 to the wizard's visible steps. Keeping them as
// numeric constants avoids accidental "off-by-one in the stepper"
// bugs.
const STEP_COUNT = 4;

type WizardData = {
  token: string;
  locale: Locale;
  timezone: string;
  masterKeyAck: boolean;
  displayName: string;
  email: string;
  password: string;
};

const initialData: WizardData = {
  token: '',
  locale: 'en',
  timezone: '',
  masterKeyAck: false,
  displayName: '',
  email: '',
  password: '',
};

export function SetupWizard() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const auth = useAuth();

  const [data, setData] = useState<WizardData>(() => ({
    ...initialData,
    locale: (i18n.resolvedLanguage as Locale) ?? 'en',
    timezone: detectTimezone(),
  }));
  const [step, setStep] = useState(1);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  // Once the wizard finishes the bootstrap state flips; the parent
  // router will swap us out. Until then, redirect immediately if a
  // session is already established (e.g. operator opened /setup
  // after the fact).
  useEffect(() => {
    if (auth.bootstrapComplete && !done) {
      navigate('/login', { replace: true });
    }
  }, [auth.bootstrapComplete, done, navigate]);

  const canAdvance = useMemo(() => {
    switch (step) {
      case 1:
        return data.token.trim().length > 0;
      case 2:
        return true; // both fields have sensible defaults
      case 3:
        return data.masterKeyAck;
      case 4:
        return (
          data.displayName.trim().length > 0 &&
          /.+@.+\..+/.test(data.email.trim()) &&
          data.password.length >= 12
        );
      default:
        return false;
    }
  }, [step, data]);

  const update = (patch: Partial<WizardData>) => setData((d) => ({ ...d, ...patch }));

  const submit = async () => {
    setSubmitting(true);
    setSubmitError(null);
    const payload: CompleteSetupRequest = {
      token: data.token.trim(),
      email: data.email.trim(),
      display_name: data.displayName.trim(),
      password: data.password,
      ...(data.locale ? { locale: data.locale } : {}),
      ...(data.timezone.trim() ? { timezone: data.timezone.trim() } : {}),
    };
    try {
      await api.setup.complete(payload);
      // Switch the dashboard UI to the chosen locale right away.
      if (data.locale) {
        void i18n.changeLanguage(data.locale);
      }
      await auth.refresh();
      setDone(true);
      // Hand off to the login screen after a short moment so the
      // success state is visible.
      setTimeout(() => navigate('/login', { replace: true }), 1200);
    } catch (err) {
      if (err instanceof ApiError) {
        switch (err.code) {
          case 'invalid_token':
            setSubmitError(t('setup.errors.invalid_token'));
            setStep(1);
            break;
          case 'already_completed':
            setSubmitError(t('setup.errors.already_completed'));
            break;
          case 'validation_failed':
            setSubmitError(t('setup.errors.validation_failed'));
            break;
          default:
            setSubmitError(err.message || t('setup.errors.generic'));
        }
      } else {
        setSubmitError(t('setup.errors.generic'));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="mx-auto flex min-h-full max-w-2xl flex-col gap-6 px-6 py-12">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t('setup.title')}</h1>
        <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('setup.subtitle')}</p>
      </header>

      <Stepper current={step} />

      {done ? (
        <DonePanel onSkip={() => navigate('/login', { replace: true })} />
      ) : (
        <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6 shadow-sm">
          {step === 1 && <TokenStep data={data} update={update} />}
          {step === 2 && <PreferencesStep data={data} update={update} />}
          {step === 3 && <MasterKeyStep data={data} update={update} />}
          {step === 4 && <AccountStep data={data} update={update} />}

          {submitError && (
            <p className="mt-4 text-sm text-[var(--color-danger)]" role="alert">
              {submitError}
            </p>
          )}

          <div className="mt-6 flex items-center justify-between">
            <button
              type="button"
              onClick={() => setStep((s) => Math.max(1, s - 1))}
              disabled={step === 1 || submitting}
              className="rounded-md border border-[var(--color-border)] bg-transparent px-4 py-2 text-sm text-[var(--color-app-fg)] transition-colors enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
            >
              {t('common.back')}
            </button>
            {step < STEP_COUNT ? (
              <button
                type="button"
                onClick={() => setStep((s) => Math.min(STEP_COUNT, s + 1))}
                disabled={!canAdvance || submitting}
                className="rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)] transition-colors enabled:hover:opacity-90 disabled:opacity-50"
              >
                {t('common.next')}
              </button>
            ) : (
              <button
                type="button"
                onClick={submit}
                disabled={!canAdvance || submitting}
                className="rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)] transition-colors enabled:hover:opacity-90 disabled:opacity-50"
              >
                {submitting ? t('setup.account.submitting') : t('common.submit')}
              </button>
            )}
          </div>
        </section>
      )}
    </div>
  );
}

// --- step components -------------------------------------------------

function Stepper({ current }: { current: number }) {
  const { t } = useTranslation();
  const titles = [
    t('setup.steps.token'),
    t('setup.steps.preferences'),
    t('setup.steps.master_key'),
    t('setup.steps.account'),
  ];
  return (
    <ol className="flex items-center gap-2 text-xs text-[var(--color-muted-fg)]">
      {titles.map((label, i) => {
        const n = i + 1;
        const active = n === current;
        const done = n < current;
        return (
          <li key={label} className="flex items-center gap-2">
            <span
              className={[
                'inline-flex h-6 w-6 items-center justify-center rounded-full border text-[11px] font-semibold',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-fg)]'
                  : done
                    ? 'border-[var(--color-accent)] text-[var(--color-accent)]'
                    : 'border-[var(--color-border)] text-[var(--color-muted-fg)]',
              ].join(' ')}
            >
              {n}
            </span>
            <span className={active ? 'text-[var(--color-app-fg)]' : ''}>{label}</span>
            {n < titles.length && <span className="mx-1 opacity-50">›</span>}
          </li>
        );
      })}
    </ol>
  );
}

function TokenStep({
  data,
  update,
}: {
  data: WizardData;
  update: (p: Partial<WizardData>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.token.title')} body={t('setup.token.body')} />
      <Field label={t('setup.token.label')}>
        <input
          autoFocus
          value={data.token}
          onChange={(e) => update({ token: e.target.value })}
          placeholder={t('setup.token.placeholder')}
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 font-mono text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
          spellCheck={false}
          autoComplete="off"
        />
      </Field>
      <p className="text-xs text-[var(--color-muted-fg)]">{t('setup.token.hint')}</p>
    </div>
  );
}

function PreferencesStep({
  data,
  update,
}: {
  data: WizardData;
  update: (p: Partial<WizardData>) => void;
}) {
  const { t, i18n } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.preferences.title')} body={t('setup.preferences.body')} />
      <Field label={t('setup.preferences.locale')}>
        <select
          value={data.locale}
          onChange={(e) => {
            const next = e.target.value as Locale;
            update({ locale: next });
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
        <input
          value={data.timezone}
          onChange={(e) => update({ timezone: e.target.value })}
          placeholder="Asia/Seoul"
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
          spellCheck={false}
          autoComplete="off"
        />
      </Field>
      <p className="text-xs text-[var(--color-muted-fg)]">{t('setup.preferences.timezone_hint')}</p>
    </div>
  );
}

function MasterKeyStep({
  data,
  update,
}: {
  data: WizardData;
  update: (p: Partial<WizardData>) => void;
}) {
  const { t } = useTranslation();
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
          checked={data.masterKeyAck}
          onChange={(e) => update({ masterKeyAck: e.target.checked })}
          className="mt-1 h-4 w-4 rounded border-[var(--color-border)] bg-[var(--color-app)] accent-[var(--color-accent)]"
        />
        <span>{t('setup.master_key.acknowledge')}</span>
      </label>
    </div>
  );
}

function AccountStep({
  data,
  update,
}: {
  data: WizardData;
  update: (p: Partial<WizardData>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <Heading title={t('setup.account.title')} body={t('setup.account.body')} />
      <Field label={t('setup.account.display_name')}>
        <input
          autoFocus
          value={data.displayName}
          onChange={(e) => update({ displayName: e.target.value })}
          autoComplete="name"
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
        />
      </Field>
      <Field label={t('setup.account.email')}>
        <input
          type="email"
          value={data.email}
          onChange={(e) => update({ email: e.target.value })}
          autoComplete="email"
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
        />
      </Field>
      <Field label={t('setup.account.password')}>
        <input
          type="password"
          value={data.password}
          onChange={(e) => update({ password: e.target.value })}
          autoComplete="new-password"
          minLength={12}
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
        />
      </Field>
      <p className="text-xs text-[var(--color-muted-fg)]">{t('setup.account.password_hint')}</p>
    </div>
  );
}

function DonePanel({ onSkip }: { onSkip: () => void }) {
  const { t } = useTranslation();
  return (
    <section className="rounded-xl border border-[var(--color-success)]/40 bg-[var(--color-surface)] p-6 shadow-sm">
      <h2 className="text-lg font-semibold">{t('setup.done.title')}</h2>
      <p className="mt-2 text-sm text-[var(--color-muted-fg)]">{t('setup.done.body')}</p>
      <button
        type="button"
        onClick={onSkip}
        className="mt-4 rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)]"
      >
        {t('setup.done.manual')}
      </button>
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

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      {children}
    </label>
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
