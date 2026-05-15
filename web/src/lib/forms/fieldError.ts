import type { TFunction } from 'i18next';
import type { FieldError } from 'react-hook-form';

// fieldError turns a react-hook-form FieldError into a displayable
// string. Messages set from zod schemas are i18n keys (e.g.
// "forms.errors.email"); messages set from applyApiErrors come from
// the server already-localized. The t() call's defaultValue option
// makes the server-provided pass-through work without manual checks.
export function fieldError(error: FieldError | undefined, t: TFunction): string | undefined {
  if (!error?.message) return undefined;
  return t(error.message, { defaultValue: error.message });
}
