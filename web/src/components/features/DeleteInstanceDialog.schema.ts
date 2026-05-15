import { z } from 'zod';

// The destructive button only activates once the user retypes the
// instance name verbatim — a confirmation pattern borrowed from
// GitHub's repo-deletion modal.
export function deleteInstanceSchema(expectedName: string) {
  return z.object({
    confirmName: z
      .string()
      .refine((v) => v.trim() === expectedName, { message: 'forms.errors.name_mismatch' }),
  });
}

export type DeleteInstanceValues = z.infer<ReturnType<typeof deleteInstanceSchema>>;
