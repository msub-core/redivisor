import { useQuery } from '@tanstack/react-query';
import { RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { api, ApiError, type SlowLogEntry, qk } from '@/lib/api';

// SlowLogCard renders SLOWLOG GET. We expose a small count picker
// instead of full pagination because Redis itself caps the slow-log
// buffer (default 128) — past a few hundred entries you're looking
// at history that's already rolled out of the server.
const COUNT_OPTIONS = [25, 50, 100, 200] as const;

export function SlowLogCard({ instanceID }: { instanceID: string }) {
  const { t, i18n } = useTranslation();
  const [count, setCount] = useState<(typeof COUNT_OPTIONS)[number]>(50);

  const slow = useQuery<SlowLogEntry[], ApiError>({
    queryKey: qk.stats.slowLog(instanceID, count),
    queryFn: () => api.stats.slowLog(instanceID, count),
    enabled: instanceID.length > 0,
  });

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">{t('stats.slowlog.title')}</h2>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('stats.slowlog.subtitle')}</p>
        </div>
        <div className="flex items-center gap-2">
          <label className="text-xs text-[var(--color-muted-fg)]">
            {t('stats.slowlog.count')}
            <select
              value={count}
              onChange={(e) =>
                setCount(Number(e.target.value) as (typeof COUNT_OPTIONS)[number])
              }
              className="ml-2 rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] px-2 py-1 text-xs focus:border-[var(--color-accent)] focus:outline-none"
            >
              {COUNT_OPTIONS.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </label>
          <button
            type="button"
            onClick={() => void slow.refetch()}
            disabled={slow.isFetching}
            aria-label={t('common.refresh')}
            className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-border)] px-3 py-1.5 text-xs text-[var(--color-muted-fg)] transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            <RefreshCw size={12} aria-hidden="true" className={slow.isFetching ? 'animate-spin' : ''} />
            {t('common.refresh')}
          </button>
        </div>
      </div>

      <div className="mt-4">
        {slow.isPending ? (
          <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
        ) : slow.isError ? (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {slow.error.code === 'connect_failed'
              ? t('stats.errors.connect_failed')
              : slow.error.code === 'slowlog_failed'
                ? t('stats.slowlog.errors.unavailable')
                : (slow.error.message ?? t('stats.errors.generic'))}
          </p>
        ) : slow.data.length === 0 ? (
          <p className="text-sm text-[var(--color-muted-fg)]">{t('stats.slowlog.empty')}</p>
        ) : (
          <table className="w-full table-fixed border-collapse text-sm">
            <thead>
              <tr className="border-b border-[var(--color-border)] text-left text-[10px] tracking-wider text-[var(--color-muted-fg)] uppercase">
                <th className="w-32 py-2">{t('stats.slowlog.columns.when')}</th>
                <th className="w-24 py-2 text-right">{t('stats.slowlog.columns.duration')}</th>
                <th className="py-2">{t('stats.slowlog.columns.command')}</th>
                <th className="w-40 py-2">{t('stats.slowlog.columns.client')}</th>
              </tr>
            </thead>
            <tbody>
              {slow.data.map((entry) => (
                <tr
                  key={entry.id}
                  className="border-b border-[var(--color-border)]/60 last:border-b-0"
                >
                  <td className="py-2 text-xs text-[var(--color-muted-fg)]">
                    {formatter.format(new Date(entry.at_unix_millis))}
                  </td>
                  <td className="py-2 text-right font-mono text-xs">
                    {formatMicros(entry.duration_micros)}
                  </td>
                  <td className="truncate py-2 pr-2 font-mono text-xs" title={renderCommand(entry)}>
                    {renderCommand(entry)}
                  </td>
                  <td className="truncate py-2 font-mono text-[10px] text-[var(--color-muted-fg)]">
                    {entry.client_addr ?? '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </section>
  );
}

function renderCommand(e: SlowLogEntry): string {
  if (e.args.length === 0) return e.command;
  // Join with a single space, but cap argument length so a single
  // huge SET payload doesn't dominate the row.
  const args = e.args.map((a) => (a.length > 60 ? a.slice(0, 60) + '…' : a)).join(' ');
  return `${e.command} ${args}`;
}

function formatMicros(usec: number): string {
  if (usec < 1_000) return `${usec}µs`;
  if (usec < 1_000_000) return `${(usec / 1_000).toFixed(1)}ms`;
  return `${(usec / 1_000_000).toFixed(2)}s`;
}
