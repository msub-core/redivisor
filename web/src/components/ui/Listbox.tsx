import { Check, ChevronDown } from 'lucide-react';
import {
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react';

import { cn } from '@/lib/cn';

export interface ListboxOption<V extends string = string> {
  value: V;
  /** Visible text inside the trigger and the dropdown row. */
  label: ReactNode;
  /** Optional smaller line under the label inside the dropdown only. */
  description?: ReactNode;
  disabled?: boolean;
}

interface ListboxProps<V extends string = string> {
  value: V;
  onChange: (next: V) => void;
  options: ListboxOption<V>[];
  /** Accessible name; required when there is no visible <label>. */
  ariaLabel?: string;
  placeholder?: ReactNode;
  disabled?: boolean;
  invalid?: boolean;
  /** Override the trigger width (default w-full). */
  className?: string;
}

// Listbox is our designed replacement for a native <select> — the
// trigger inherits the same chrome as <Input>/<Select> so the wizard
// stays visually consistent, and the dropdown is a custom popover so
// the option list is themed instead of using the OS picker.
//
// ARIA: implements the listbox pattern (not combobox, since we don't
// support free text). The hidden <select name=...> mirrors the value so
// the component drops into a <form> without extra wiring.
export function Listbox<V extends string = string>({
  value,
  onChange,
  options,
  ariaLabel,
  placeholder,
  disabled,
  invalid,
  className,
}: ListboxProps<V>) {
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState<number>(() =>
    Math.max(
      0,
      options.findIndex((o) => o.value === value),
    ),
  );

  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const listRef = useRef<HTMLUListElement | null>(null);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const id = useId();
  const listId = `${id}-list`;

  const selected = useMemo(() => options.find((o) => o.value === value), [options, value]);

  // Reset the keyboard cursor to the current value every time the menu
  // opens — otherwise a user who clicked away mid-navigation comes
  // back to a stale "active" row.
  useEffect(() => {
    if (open) {
      const idx = options.findIndex((o) => o.value === value);
      setActiveIndex(idx >= 0 ? idx : 0);
      // Defer focus to next frame so the popover is mounted.
      const id = requestAnimationFrame(() => listRef.current?.focus());
      return () => cancelAnimationFrame(id);
    }
  }, [open, options, value]);

  // Click outside closes; scroll active option into view when it moves.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('pointerdown', onPointerDown);
    return () => document.removeEventListener('pointerdown', onPointerDown);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const node = listRef.current?.querySelector<HTMLElement>(
      `[data-index="${activeIndex}"]`,
    );
    node?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, open]);

  const commit = useCallback(
    (idx: number) => {
      const opt = options[idx];
      if (!opt || opt.disabled) return;
      onChange(opt.value);
      setOpen(false);
      // Return focus to the trigger so keyboard tab order is preserved.
      requestAnimationFrame(() => triggerRef.current?.focus());
    },
    [onChange, options],
  );

  const onTriggerKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (disabled) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      setOpen(true);
    }
  };

  const onListKey = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      setOpen(false);
      triggerRef.current?.focus();
      return;
    }
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      commit(activeIndex);
      return;
    }
    const enabledIndexes = options
      .map((o, i) => (o.disabled ? -1 : i))
      .filter((i) => i >= 0);
    if (enabledIndexes.length === 0) return;
    const pos = enabledIndexes.indexOf(activeIndex);
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      const next = enabledIndexes[(pos + 1) % enabledIndexes.length];
      if (next !== undefined) setActiveIndex(next);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      const next =
        enabledIndexes[(pos - 1 + enabledIndexes.length) % enabledIndexes.length];
      if (next !== undefined) setActiveIndex(next);
    } else if (e.key === 'Home') {
      e.preventDefault();
      const first = enabledIndexes[0];
      if (first !== undefined) setActiveIndex(first);
    } else if (e.key === 'End') {
      e.preventDefault();
      const last = enabledIndexes[enabledIndexes.length - 1];
      if (last !== undefined) setActiveIndex(last);
    }
  };

  const triggerBorder = invalid
    ? 'border-[var(--color-danger)] focus:border-[var(--color-danger)]'
    : 'border-[var(--color-border-strong)] focus:border-[var(--color-accent)]';

  return (
    <div ref={rootRef} className={cn('relative', className)}>
      <button
        ref={triggerRef}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-label={ariaLabel}
        aria-invalid={invalid || undefined}
        disabled={disabled}
        onClick={() => !disabled && setOpen((v) => !v)}
        onKeyDown={onTriggerKey}
        className={cn(
          'flex h-9 w-full items-center justify-between gap-2 rounded-md border bg-[var(--color-app)] px-3 text-left text-sm text-[var(--color-app-fg)] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50',
          triggerBorder,
        )}
      >
        <span className={cn('truncate', !selected && 'text-[var(--color-fg-faint)]')}>
          {selected ? selected.label : (placeholder ?? ' ')}
        </span>
        <ChevronDown
          size={14}
          aria-hidden="true"
          className={cn(
            'shrink-0 text-[var(--color-muted-fg)] transition-transform',
            open && 'rotate-180',
          )}
        />
      </button>

      {open ? (
        <ul
          ref={listRef}
          id={listId}
          role="listbox"
          aria-label={ariaLabel}
          aria-activedescendant={`${id}-opt-${activeIndex}`}
          tabIndex={-1}
          onKeyDown={onListKey}
          className="absolute z-40 mt-1.5 max-h-72 w-full overflow-y-auto rounded-md border border-[var(--color-border-strong)] bg-[var(--color-surface)] p-1 shadow-lg focus:outline-none"
        >
          {options.map((opt, i) => {
            const active = i === activeIndex;
            const isSelected = opt.value === value;
            return (
              <li
                key={opt.value}
                id={`${id}-opt-${i}`}
                role="option"
                aria-selected={isSelected}
                aria-disabled={opt.disabled || undefined}
                data-index={i}
                onMouseEnter={() => !opt.disabled && setActiveIndex(i)}
                onClick={() => commit(i)}
                className={cn(
                  'flex cursor-pointer items-start justify-between gap-2 rounded px-2.5 py-1.5 text-sm',
                  opt.disabled
                    ? 'cursor-not-allowed text-[var(--color-fg-faint)]'
                    : active
                      ? 'bg-[var(--color-muted)] text-[var(--color-app-fg)]'
                      : 'text-[var(--color-app-fg)]',
                )}
              >
                <span className="flex min-w-0 flex-col">
                  <span className="truncate">{opt.label}</span>
                  {opt.description ? (
                    <span className="truncate text-xs text-[var(--color-muted-fg)]">
                      {opt.description}
                    </span>
                  ) : null}
                </span>
                {isSelected ? (
                  <Check
                    size={14}
                    aria-hidden="true"
                    className="mt-0.5 shrink-0 text-[var(--color-accent)]"
                  />
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : null}
    </div>
  );
}
