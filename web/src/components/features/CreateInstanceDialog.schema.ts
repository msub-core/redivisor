import { z } from 'zod';

export const createInstanceSchema = z.object({
  name: z.string().trim().min(1, 'forms.errors.required'),
  addr: z.string().trim().min(1, 'forms.errors.required'),
  db: z.string().refine(
    (v) => {
      const trimmed = v.trim();
      if (trimmed === '') return true;
      const n = Number(trimmed);
      return Number.isInteger(n) && n >= 0;
    },
    { message: 'forms.errors.integer_min_zero' },
  ),
  username: z.string(),
  password: z.string(),
  tags: z.string(),
});

export type CreateInstanceValues = z.infer<typeof createInstanceSchema>;
