import { toast as sonner } from 'sonner';

import { ApiError } from '@/lib/api';
import i18n from '@/lib/i18n';

// Thin wrapper around sonner that knows about ApiError and looks up
// `errors.<code>` translations. Components should reach for this
// helper instead of importing sonner directly so the localization
// layer stays in one place.
export const toast = {
  success: (key: string, vars?: Record<string, unknown>) => {
    sonner.success(i18n.t(key, vars));
  },
  error: (err: unknown, fallbackKey = 'toast.generic_error') => {
    sonner.error(toErrorMessage(err, fallbackKey));
  },
  info: (key: string, vars?: Record<string, unknown>) => {
    sonner(i18n.t(key, vars));
  },
};

function toErrorMessage(err: unknown, fallbackKey: string): string {
  if (err instanceof ApiError) {
    // `defaultValue: ''` makes i18next return an empty string when the
    // key is missing, so we can detect the miss instead of getting the
    // key back as text.
    const localized = i18n.t(`errors.${err.code}`, { defaultValue: '' });
    if (localized) return localized;
    return err.message || i18n.t(fallbackKey);
  }
  return i18n.t(fallbackKey);
}
