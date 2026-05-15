import { useTranslation } from 'react-i18next';

import { type Locale, SUPPORTED_LOCALES } from '@/lib/i18n';

export function LocaleSwitcher() {
  const { t, i18n } = useTranslation();
  const current = (i18n.resolvedLanguage ?? 'en') as Locale;

  return (
    <label className="flex items-center gap-2 text-sm text-[var(--color-muted-fg)]">
      <span className="sr-only">{t('language.label')}</span>
      <select
        aria-label={t('language.label')}
        value={current}
        onChange={(event) => {
          void i18n.changeLanguage(event.target.value);
        }}
        className="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[var(--color-app-fg)] focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]"
      >
        {SUPPORTED_LOCALES.map((locale) => (
          <option key={locale} value={locale}>
            {t(`language.${locale}`)}
          </option>
        ))}
      </select>
    </label>
  );
}
