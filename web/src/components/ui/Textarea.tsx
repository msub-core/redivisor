import { forwardRef, type TextareaHTMLAttributes } from 'react';

import { cn } from '@/lib/cn';

const base =
  'block w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] ' +
  'px-3 py-2 text-sm text-[var(--color-app-fg)] placeholder:text-[var(--color-muted-fg)] ' +
  'focus:border-[var(--color-accent)] focus:outline-none disabled:cursor-not-allowed ' +
  'disabled:opacity-50';

export const Textarea = forwardRef<
  HTMLTextAreaElement,
  TextareaHTMLAttributes<HTMLTextAreaElement>
>(({ className, ...rest }, ref) => (
  <textarea ref={ref} className={cn(base, className)} {...rest} />
));
Textarea.displayName = 'Textarea';
