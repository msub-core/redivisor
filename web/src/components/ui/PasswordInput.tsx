import { Eye, EyeOff } from 'lucide-react';
import { forwardRef, type InputHTMLAttributes, useState } from 'react';

import { cn } from '@/lib/cn';

import { Input } from './Input';

interface PasswordInputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
  invalid?: boolean;
  /** Initial visibility — almost always false. */
  defaultVisible?: boolean;
  /** Accessible label for the show/hide toggle button. */
  toggleAriaLabel?: { show: string; hide: string };
}

// PasswordInput wraps <Input> with a reveal toggle on the right side.
// Use this for *entering* a password (account creation, login). For
// confirmation fields where you want to force the user to re-type
// blind, keep using <Input type="password"> directly.
export const PasswordInput = forwardRef<HTMLInputElement, PasswordInputProps>(
  (
    { defaultVisible = false, toggleAriaLabel, className, ...rest },
    ref,
  ) => {
    const [visible, setVisible] = useState(defaultVisible);
    const labels = toggleAriaLabel ?? { show: 'Show password', hide: 'Hide password' };
    return (
      <div className={cn('relative', className)}>
        <Input ref={ref} type={visible ? 'text' : 'password'} className="pr-10" {...rest} />
        <button
          type="button"
          onClick={() => setVisible((v) => !v)}
          aria-label={visible ? labels.hide : labels.show}
          aria-pressed={visible}
          className={
            'absolute top-1/2 right-1.5 inline-flex h-7 w-7 -translate-y-1/2 ' +
            'items-center justify-center rounded text-[var(--color-muted-fg)] ' +
            'transition-colors hover:bg-[var(--color-muted)] hover:text-[var(--color-app-fg)] ' +
            'focus-visible:outline-none focus-visible:ring-2 ' +
            'focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 ' +
            'focus-visible:ring-offset-[var(--color-app)]'
          }
        >
          {visible ? <EyeOff size={14} aria-hidden /> : <Eye size={14} aria-hidden />}
        </button>
      </div>
    );
  },
);
PasswordInput.displayName = 'PasswordInput';
