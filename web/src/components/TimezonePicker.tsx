import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { Modal } from './Modal';

type Props = {
  value: string;
  onChange: (next: string) => void;
  placeholder?: string;
  ariaLabel?: string;
};

// TimezonePicker renders a button-like field that opens a searchable
// IANA timezone dialog. The dialog supports both list-pick and direct
// text entry — the search input doubles as a custom-value input.
export function TimezonePicker({ value, onChange, placeholder, ariaLabel }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);

  const offset = useMemo(() => (value ? formatOffset(value) : ''), [value]);
  const localTime = useMemo(() => (value ? formatLocalTime(value) : ''), [value]);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={ariaLabel}
        className="flex w-full items-center justify-between gap-3 rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-left text-sm text-[var(--color-app-fg)] transition-colors hover:bg-[var(--color-muted)] focus:border-[var(--color-accent)] focus:outline-none"
      >
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium">
            {value || (
              <span className="text-[var(--color-muted-fg)]">
                {placeholder ?? t('timezone_picker.empty')}
              </span>
            )}
          </span>
          {value && (
            <span className="truncate text-xs text-[var(--color-muted-fg)]">
              {[offset, localTime].filter(Boolean).join(' · ')}
            </span>
          )}
        </span>
        <span className="shrink-0 text-xs text-[var(--color-muted-fg)]">
          {t('timezone_picker.browse')}
        </span>
      </button>

      <TimezoneDialog
        open={open}
        initialValue={value}
        onCancel={() => setOpen(false)}
        onApply={(next) => {
          onChange(next);
          setOpen(false);
        }}
      />
    </>
  );
}

function TimezoneDialog({
  open,
  initialValue,
  onCancel,
  onApply,
}: {
  open: boolean;
  initialValue: string;
  onCancel: () => void;
  onApply: (next: string) => void;
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState(initialValue);
  const inputRef = useRef<HTMLInputElement | null>(null);

  // Reset the input whenever the dialog reopens so it reflects the
  // currently committed value rather than stale typing.
  useEffect(() => {
    if (open) {
      setQuery(initialValue);
      // Defer focus so the native <dialog> finishes its open animation.
      const id = requestAnimationFrame(() => inputRef.current?.focus());
      return () => cancelAnimationFrame(id);
    }
  }, [open, initialValue]);

  const allZones = useMemo(() => listTimezones(), []);
  const filtered = useMemo(() => filterZones(allZones, query), [allZones, query]);
  const grouped = useMemo(() => groupByRegion(filtered), [filtered]);

  const trimmed = query.trim();
  const customValid = trimmed.length > 0 && isValidTimezone(trimmed);
  const customAlreadyListed = filtered.some(
    (z) => z.toLowerCase() === trimmed.toLowerCase(),
  );
  const showCustomCta = trimmed.length > 0 && !customAlreadyListed;

  return (
    <Modal open={open} onClose={onCancel} title={t('timezone_picker.title')}>
      <div className="flex flex-col gap-3">
        <input
          ref={inputRef}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t('timezone_picker.search_placeholder')}
          className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
          spellCheck={false}
          autoComplete="off"
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              if (filtered.length > 0 && filtered[0]) {
                onApply(filtered[0]);
              } else if (customValid) {
                onApply(trimmed);
              }
            }
          }}
        />

        <div className="h-72 overflow-y-auto rounded-md border border-[var(--color-border)] bg-[var(--color-app)]">
          {grouped.length === 0 ? (
            <div className="flex h-full items-center justify-center px-4 text-center text-sm text-[var(--color-muted-fg)]">
              {t('timezone_picker.empty_results')}
            </div>
          ) : (
            grouped.map(([region, zones]) => (
              <div key={region} className="border-b border-[var(--color-border)] last:border-b-0">
                <div className="sticky top-0 bg-[var(--color-surface)] px-3 py-1.5 text-xs font-semibold uppercase tracking-wide text-[var(--color-muted-fg)]">
                  {region}
                </div>
                <ul>
                  {zones.map((tz) => {
                    const selected = tz === initialValue;
                    return (
                      <li key={tz}>
                        <button
                          type="button"
                          onClick={() => onApply(tz)}
                          className={[
                            'flex w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm transition-colors',
                            selected
                              ? 'bg-[var(--color-accent)]/10 text-[var(--color-app-fg)]'
                              : 'text-[var(--color-app-fg)] hover:bg-[var(--color-muted)]',
                          ].join(' ')}
                        >
                          <span className="flex min-w-0 flex-col">
                            <span className="truncate">{cityOf(tz)}</span>
                            <span className="truncate text-xs text-[var(--color-muted-fg)]">
                              {tz}
                            </span>
                          </span>
                          <span className="shrink-0 text-xs tabular-nums text-[var(--color-muted-fg)]">
                            {formatOffset(tz)}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))
          )}
        </div>

        {showCustomCta && (
          <div className="rounded-md border border-[var(--color-border)] bg-[var(--color-app)] p-3 text-sm">
            <p className="text-[var(--color-muted-fg)]">
              {t('timezone_picker.custom_hint')}
            </p>
            <div className="mt-2 flex items-center justify-between gap-3">
              <code className="truncate text-[var(--color-app-fg)]">{trimmed}</code>
              <button
                type="button"
                onClick={() => onApply(trimmed)}
                disabled={!customValid}
                className="shrink-0 rounded-md border border-[var(--color-accent)] bg-transparent px-3 py-1.5 text-xs font-medium text-[var(--color-accent)] transition-colors enabled:hover:bg-[var(--color-accent)]/10 disabled:opacity-50"
              >
                {customValid
                  ? t('timezone_picker.use_custom')
                  : t('timezone_picker.invalid')}
              </button>
            </div>
          </div>
        )}

        <div className="flex items-center justify-end gap-2">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-md border border-[var(--color-border)] bg-transparent px-4 py-2 text-sm text-[var(--color-app-fg)] transition-colors hover:bg-[var(--color-muted)]"
          >
            {t('common.cancel')}
          </button>
        </div>
      </div>
    </Modal>
  );
}

// --- helpers ---------------------------------------------------------

// Fallback covers the major hubs in each region; only used when the
// runtime is too old to expose Intl.supportedValuesOf('timeZone').
const FALLBACK_TIMEZONES = [
  'UTC',
  'Africa/Cairo',
  'Africa/Johannesburg',
  'Africa/Lagos',
  'Africa/Nairobi',
  'America/Anchorage',
  'America/Argentina/Buenos_Aires',
  'America/Bogota',
  'America/Chicago',
  'America/Denver',
  'America/Halifax',
  'America/Los_Angeles',
  'America/Mexico_City',
  'America/New_York',
  'America/Phoenix',
  'America/Sao_Paulo',
  'America/Santiago',
  'America/Toronto',
  'America/Vancouver',
  'Asia/Bangkok',
  'Asia/Dubai',
  'Asia/Hong_Kong',
  'Asia/Jakarta',
  'Asia/Karachi',
  'Asia/Kolkata',
  'Asia/Kuala_Lumpur',
  'Asia/Manila',
  'Asia/Riyadh',
  'Asia/Seoul',
  'Asia/Shanghai',
  'Asia/Singapore',
  'Asia/Taipei',
  'Asia/Tehran',
  'Asia/Tokyo',
  'Atlantic/Reykjavik',
  'Australia/Brisbane',
  'Australia/Melbourne',
  'Australia/Perth',
  'Australia/Sydney',
  'Europe/Amsterdam',
  'Europe/Athens',
  'Europe/Berlin',
  'Europe/Brussels',
  'Europe/Bucharest',
  'Europe/Dublin',
  'Europe/Helsinki',
  'Europe/Istanbul',
  'Europe/Lisbon',
  'Europe/London',
  'Europe/Madrid',
  'Europe/Moscow',
  'Europe/Paris',
  'Europe/Prague',
  'Europe/Rome',
  'Europe/Stockholm',
  'Europe/Vienna',
  'Europe/Warsaw',
  'Europe/Zurich',
  'Pacific/Auckland',
  'Pacific/Fiji',
  'Pacific/Honolulu',
];

function listTimezones(): string[] {
  try {
    const intlAny = Intl as unknown as {
      supportedValuesOf?: (key: string) => string[];
    };
    if (typeof intlAny.supportedValuesOf === 'function') {
      const zones = intlAny.supportedValuesOf('timeZone');
      if (Array.isArray(zones) && zones.length > 0) {
        return zones;
      }
    }
  } catch {
    // fall through
  }
  return FALLBACK_TIMEZONES;
}

function filterZones(zones: string[], query: string): string[] {
  const q = query.trim().toLowerCase();
  if (!q) return zones;
  return zones.filter((tz) => {
    const lower = tz.toLowerCase();
    if (lower.includes(q)) return true;
    return cityOf(tz).toLowerCase().includes(q);
  });
}

function regionOf(tz: string): string {
  const slash = tz.indexOf('/');
  if (slash === -1) return 'UTC';
  return tz.slice(0, slash);
}

function cityOf(tz: string): string {
  const slash = tz.lastIndexOf('/');
  const tail = slash === -1 ? tz : tz.slice(slash + 1);
  return tail.replace(/_/g, ' ');
}

function groupByRegion(zones: string[]): Array<[string, string[]]> {
  const map = new Map<string, string[]>();
  for (const tz of zones) {
    const region = regionOf(tz);
    const bucket = map.get(region);
    if (bucket) bucket.push(tz);
    else map.set(region, [tz]);
  }
  // UTC bucket first if present, then alphabetical.
  return [...map.entries()].sort(([a], [b]) => {
    if (a === b) return 0;
    if (a === 'UTC') return -1;
    if (b === 'UTC') return 1;
    return a.localeCompare(b);
  });
}

function isValidTimezone(tz: string): boolean {
  try {
    // Throws RangeError on unknown IANA name.
    new Intl.DateTimeFormat('en-US', { timeZone: tz });
    return true;
  } catch {
    return false;
  }
}

function formatOffset(tz: string): string {
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      timeZoneName: 'shortOffset',
    }).formatToParts(new Date());
    const name = parts.find((p) => p.type === 'timeZoneName')?.value ?? '';
    // "GMT" prefix is friendlier as "UTC" and we normalize "GMT" alone to "UTC±00:00".
    const normalized = name.replace(/^GMT/, 'UTC');
    return normalized === 'UTC' ? 'UTC±00:00' : normalized;
  } catch {
    return '';
  }
}

function formatLocalTime(tz: string): string {
  try {
    return new Intl.DateTimeFormat(undefined, {
      timeZone: tz,
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(new Date());
  } catch {
    return '';
  }
}
