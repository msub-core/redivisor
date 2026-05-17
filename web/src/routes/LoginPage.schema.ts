import { z } from 'zod';

// The identifier accepts a username or an email — backend resolves
// either. We don't validate the shape here because users sometimes
// type partial values; the server's bad_credentials response is the
// single source of truth.
export const loginSchema = z.object({
  identifier: z.string().min(1, 'forms.errors.required'),
  password: z.string().min(1, 'forms.errors.required'),
});

export type LoginValues = z.infer<typeof loginSchema>;
