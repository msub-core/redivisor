import { useQuery } from '@tanstack/react-query';
import { RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { api, ApiError, type CommandStat, qk } from '@/lib/api';

// CommandStatsCard renders `INFO commandstats`. The view is sortable
// by calls / total time so an operator chasing a hot path can flip
// orientation without scrolling.
type SortKey = 'calls' | 'usec_total' | 'usec_per_call';

export function CommandStatsCard({ instanceID }: { instanceID: string }) {
  const { t } = useTranslation();
  const [sortBy, setSortBy] = useState<SortKey>('calls');

  const stats = useQuery<CommandStat[], ApiError>({
    queryKey: qk.stats.commandStats(instanceID),
    queryFn: () => api.stats.commandStats(instanceID),
    enabled: instanceID.length > 0,
  });

  // Top 20 only — past that, the table gets too long to be useful in
  // a card. The full sorted set is still available via the API.
  const rows = (stats.data ?? [])
    .slice()
    .sort((a, b) => b[sortBy] - a[sortBy])
    .slice(0, 20);

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">{t('stats.commandstats.title')}</h2>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
            {t('stats.commandstats.subtitle')}
          </p>
        </div>
        <button
          type="button"
          onClick={() => void stats.refetch()}
          disabled={stats.isFetching}
          aria-label={t('common.refresh')}
          className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-border)] px-3 py-1.5 text-xs text-[var(--color-muted-fg)] transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
        >
          <RefreshCw size={12} aria-hidden="true" className={stats.isFetching ? 'animate-spin' : ''} />
          {t('common.refresh')}
        </button>
      </div>

      <div className="mt-4">
        {stats.isPending ? (
          <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
        ) : stats.isError ? (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {stats.error.code === 'connect_failed'
              ? t('stats.errors.connect_failed')
              : stats.error.code === 'stats_failed'
                ? t('stats.commandstats.errors.unavailable')
                : (stats.error.message ?? t('stats.errors.generic'))}
          </p>
        ) : rows.length === 0 ? (
          <p className="text-sm text-[var(--color-muted-fg)]">
            {t('stats.commandstats.empty')}
          </p>
        ) : (
          <table className="w-full table-fixed border-collapse text-sm">
            <thead>
              <tr className="border-b border-[var(--color-border)] text-left text-[10px] tracking-wider text-[var(--color-muted-fg)] uppercase">
                <th className="py-2">{t('stats.commandstats.columns.command')}</th>
                <Th sortKey="calls" sortBy={sortBy} onSelect={setSortBy}>
                  {t('stats.commandstats.columns.calls')}
                </Th>
                <Th sortKey="usec_total" sortBy={sortBy} onSelect={setSortBy}>
                  {t('stats.commandstats.columns.total')}
                </Th>
                <Th sortKey="usec_per_call" sortBy={sortBy} onSelect={setSortBy}>
                  {t('stats.commandstats.columns.per_call')}
                </Th>
                <th className="w-16 py-2 text-right">
                  {t('stats.commandstats.columns.failed')}
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr
                  key={row.command}
                  className="border-b border-[var(--color-border)]/60 last:border-b-0"
                >
                  <td className="truncate py-2 pr-2 font-mono text-xs">{row.command}</td>
                  <td className="py-2 text-right font-mono text-xs">
                    {row.calls.toLocaleString()}
                  </td>
                  <td className="py-2 text-right font-mono text-xs">
                    {formatDuration(row.usec_total)}
                  </td>
                  <td className="py-2 text-right font-mono text-xs">
                    {row.usec_per_call.toFixed(2)}µs
                  </td>
                  <td className="py-2 text-right font-mono text-xs">
                    {row.failed_calls > 0 ? (
                      <span className="text-[var(--color-danger)]">
                        {row.failed_calls.toLocaleString()}
                      </span>
                    ) : (
                      '—'
                    )}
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

function Th({
  sortKey,
  sortBy,
  onSelect,
  children,
}: {
  sortKey: SortKey;
  sortBy: SortKey;
  onSelect: (k: SortKey) => void;
  children: React.ReactNode;
}) {
  const active = sortKey === sortBy;
  return (
    <th className="w-28 py-2 text-right">
      <button
        type="button"
        onClick={() => onSelect(sortKey)}
        className={`tracking-wider uppercase ${
          active ? 'text-[var(--color-app-fg)]' : 'text-[var(--color-muted-fg)]'
        } hover:text-[var(--color-app-fg)]`}
      >
        {children}
        {active ? ' ↓' : ''}
      </button>
    </th>
  );
}

// formatDuration takes microseconds and picks the largest sensible
// unit. Most Redis commands stay well under 1ms aggregate; long-tail
// admin commands can land in the second range.
function formatDuration(usec: number): string {
  if (usec < 1_000) return `${usec}µs`;
  if (usec < 1_000_000) return `${(usec / 1_000).toFixed(1)}ms`;
  return `${(usec / 1_000_000).toFixed(2)}s`;
}
