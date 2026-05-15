import i18n from 'i18next';
import LanguageDetector from 'i18next-browser-languagedetector';
import { initReactI18next } from 'react-i18next';

import ko from '@/locales/ko/common.json';
import en from '@/locales/en/common.json';
import zhCN from '@/locales/zh-CN/common.json';

// redivisor i18n bootstrap.
//
// Catalogs are bundled into the JS to keep runtime simple; once the
// number of strings outgrows the bundle, we'll switch to i18next-http-
// backend and load locales on demand. English is the fallback so any
// missing key has a graceful default.
export const SUPPORTED_LOCALES = ['ko', 'en', 'zh-CN'] as const;
export type Locale = (typeof SUPPORTED_LOCALES)[number];

const STORAGE_KEY = 'redivisor.locale';

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: {
      ko: { common: ko },
      en: { common: en },
      'zh-CN': { common: zhCN },
    },
    fallbackLng: 'en',
    supportedLngs: SUPPORTED_LOCALES as unknown as string[],
    ns: ['common'],
    defaultNS: 'common',
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: STORAGE_KEY,
      caches: ['localStorage'],
    },
    interpolation: {
      escapeValue: false, // React already escapes
    },
  });

export default i18n;
