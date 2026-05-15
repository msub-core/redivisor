import type { FieldValues, Path, UseFormReturn } from 'react-hook-form';

import { ApiError } from '@/lib/api';

// applyApiErrors maps ApiError.details (a flat field-name -> message
// map) onto react-hook-form field errors. Useful when a 422 from the
// backend names which field failed validation.
export function applyApiErrors<T extends FieldValues>(
  form: UseFormReturn<T, unknown, T>,
  err: unknown,
): void {
  if (!(err instanceof ApiError) || !err.details) return;
  for (const [field, message] of Object.entries(err.details)) {
    form.setError(field as Path<T>, { type: 'server', message });
  }
}
