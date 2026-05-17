import { z } from 'zod';

import { SUPPORTED_LOCALES } from '@/lib/i18n';

// Username pattern must match the backend validator in internal/users
// (ValidateUsername). Keeping the literal regex in sync is intentional:
// the schemas are independent but the error surface should be the same.
const USERNAME_PATTERN = /^[A-Za-z0-9._-]{3,32}$/;

// The token field is intentionally unconditional in the schema: when
// the backend exempts the request (loopback) the wizard skips the
// token step entirely. When the step is rendered, SetupWizard checks
// non-emptiness via form.watch() rather than relying on schema
// validation, which keeps the schema interpretation stable.
export const setupSchema = z
  .object({
    token: z.string(),
    locale: z.enum(SUPPORTED_LOCALES),
    timezone: z.string(),
    masterKeyAck: z.boolean().refine((v) => v === true, {
      message: 'forms.errors.required',
    }),
    displayName: z.string().trim().min(1, 'forms.errors.required'),
    username: z
      .string()
      .trim()
      .min(1, 'forms.errors.required')
      .regex(USERNAME_PATTERN, 'forms.errors.username'),
    // Email is optional metadata. Empty string is fine; non-empty must
    // look like an email.
    email: z
      .string()
      .trim()
      .optional()
      .refine((v) => !v || /.+@.+\..+/.test(v), 'forms.errors.email'),
    password: z.string().min(8, 'forms.errors.password_min'),
    passwordConfirm: z.string().min(1, 'forms.errors.required'),
  })
  .refine((data) => data.password === data.passwordConfirm, {
    path: ['passwordConfirm'],
    message: 'forms.errors.password_mismatch',
  });

export type SetupValues = z.infer<typeof setupSchema>;
