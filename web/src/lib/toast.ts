import { toast as sonner } from 'sonner';

import { ApiError } from '@/lib/api';
import i18n from '@/lib/i18n';

// Thin wrapper around sonner that knows about ApiError and looks up
// `errors.<code>` translations. Components should reach for this
// helper instead of importing sonner directly so the localization
// layer stays in one place. Visual style of the toast itself is
// configured globally on <Toaster> in main.tsx via toastOptions so
// every toast carries the same design tokens.
export const toast = {
  success: (key: string, vars?: Record<string, unknown>) => {
    sonner.success(i18n.t(key, vars));
  },
  error: (err: unknown, fallbackKey = 'toast.generic_error') => {
    sonner.error(toErrorMessage(err, fallbackKey));
  },
  warning: (key: string, vars?: Record<string, unknown>) => {
    sonner.warning(i18n.t(key, vars));
  },
  info: (key: string, vars?: Record<string, unknown>) => {
    sonner(i18n.t(key, vars));
  },
  /** Pass a raw, already-translated message — for messages assembled
   * outside an i18n key (e.g. backend descriptions). */
  raw: {
    success: (msg: string) => sonner.success(msg),
    error: (msg: string) => sonner.error(msg),
    warning: (msg: string) => sonner.warning(msg),
    info: (msg: string) => sonner(msg),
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
