import { useTranslation } from 'react-i18next';

import { Listbox, type ListboxOption } from '@/components/ui/Listbox';
import { type Locale, SUPPORTED_LOCALES } from '@/lib/i18n';

export function LocaleSwitcher() {
  const { t, i18n } = useTranslation();
  const current = (i18n.resolvedLanguage ?? 'en') as Locale;

  const options: ListboxOption<Locale>[] = SUPPORTED_LOCALES.map((locale) => ({
    value: locale,
    label: t(`language.${locale}`),
  }));

  return (
    <Listbox<Locale>
      value={current}
      onChange={(next) => void i18n.changeLanguage(next)}
      options={options}
      ariaLabel={t('language.label')}
      className="w-32"
    />
  );
}
