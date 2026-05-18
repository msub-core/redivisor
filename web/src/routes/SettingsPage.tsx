import { useTranslation } from 'react-i18next';

import { Card, CardBody, CardHeader } from '@/components/ui/Card';
import { Field } from '@/components/ui/Field';
import { Listbox, type ListboxOption } from '@/components/ui/Listbox';
import { PageHeader } from '@/components/ui/PageHeader';
import { type Locale, SUPPORTED_LOCALES } from '@/lib/i18n';
import { SUPPORTED_THEMES, type Theme, useTheme } from '@/lib/theme';

// SettingsPage hosts dashboard-wide display preferences. For now those
// are language and theme, both stored in localStorage on this browser.
// New per-user preferences (density, default landing page, etc.) should
// be added as additional Card sections below.
export function SettingsPage() {
  const { t, i18n } = useTranslation();
  const { theme, setTheme } = useTheme();

  const localeOptions: ListboxOption<Locale>[] = SUPPORTED_LOCALES.map((locale) => ({
    value: locale,
    label: t(`language.${locale}`),
  }));

  const themeOptions: ListboxOption<Theme>[] = SUPPORTED_THEMES.map((value) => ({
    value,
    label: t(`theme.${value}`),
    description: t(`settings.theme_options.${value}_hint`),
  }));

  const currentLocale = (i18n.resolvedLanguage ?? 'en') as Locale;

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
      <PageHeader title={t('settings.title')} description={t('settings.subtitle')} />

      <Card>
        <CardHeader
          title={t('settings.appearance.title')}
          subtitle={t('settings.appearance.subtitle')}
        />
        <CardBody>
          <Field label={t('theme.label')}>
            <Listbox<Theme>
              value={theme}
              onChange={setTheme}
              options={themeOptions}
              ariaLabel={t('theme.label')}
              className="w-full max-w-xs"
            />
          </Field>
        </CardBody>
      </Card>

      <Card>
        <CardHeader
          title={t('settings.language.title')}
          subtitle={t('settings.language.subtitle')}
        />
        <CardBody>
          <Field label={t('language.label')}>
            <Listbox<Locale>
              value={currentLocale}
              onChange={(next) => void i18n.changeLanguage(next)}
              options={localeOptions}
              ariaLabel={t('language.label')}
              className="w-full max-w-xs"
            />
          </Field>
        </CardBody>
      </Card>
    </div>
  );
}
