import { z } from 'zod';

export const loginSchema = z.object({
  email: z.string().min(1, 'forms.errors.required').email('forms.errors.email'),
  password: z.string().min(1, 'forms.errors.required'),
});

export type LoginValues = z.infer<typeof loginSchema>;
