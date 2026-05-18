import { useQuery } from '@tanstack/react-query';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router-dom';

import { BackupStatusChip } from '@/components/features/BackupStatusChip';
import { api, type ApiError, type BackupRun, type Instance, qk } from '@/lib/api';
import { formatBytes, formatDuration } from '@/lib/format';

export function BackupsPage() {
  const { t, i18n } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();
  const instanceFilter = searchParams.get('instance') ?? '';

  const instancesQuery = useQuery<Instance[], ApiError>({
    queryKey: qk.instances.list(),
    queryFn: api.instances.list,
  });

  const runsQuery = useQuery<BackupRun[], ApiError>({
    queryKey: qk.backups.list(instanceFilter ? { instance: instanceFilter } : undefined),
    queryFn: () => api.backups.list(instanceFilter ? { instance: instanceFilter } : undefined),
  });

  const instanceMap = useMemo(() => {
    const m = new Map<string, Instance>();
    for (const inst of instancesQuery.data ?? []) m.set(inst.id, inst);
    return m;
  }, [instancesQuery.data]);

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">{t('backups.title')}</h1>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('backups.subtitle')}</p>
        </div>
        <div className="flex items-center gap-2">
          <select
            value={instanceFilter}
            onChange={(e) => {
              const next = new URLSearchParams(searchParams);
              if (e.target.value) {
                next.set('instance', e.target.value);
              } else {
                next.delete('instance');
              }
              setSearchParams(next, { replace: true });
            }}
            className="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1.5 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none"
            aria-label={t('backups.actions.filter_all')}
          >
            <option value="">{t('backups.actions.filter_all')}</option>
            {(instancesQuery.data ?? []).map((inst) => (
              <option key={inst.id} value={inst.id}>
                {inst.name}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={() => runsQuery.refetch()}
            disabled={runsQuery.isFetching}
            className="rounded-md border border-[var(--color-border)] bg-transparent px-3 py-1.5 text-sm text-[var(--color-app-fg)] enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            {t('backups.actions.refresh')}
          </button>
        </div>
      </header>

      {runsQuery.isPending && (
        <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
      )}

      {runsQuery.error && (
        <p className="text-sm text-[var(--color-danger)]" role="alert">
          {t('backups.errors.load')}{' '}
          <span className="font-mono text-xs">[{runsQuery.error.code}]</span>
        </p>
      )}

      {runsQuery.data && runsQuery.data.length === 0 && <EmptyState />}

      {runsQuery.data && runsQuery.data.length > 0 && (
        <BackupsTable runs={runsQuery.data} instances={instanceMap} formatter={formatter} />
      )}
    </div>
  );
}

function EmptyState() {
  const { t } = useTranslation();
  return (
    <div className="rounded-xl border border-dashed border-[var(--color-border)] bg-[var(--color-surface)] p-12 text-center">
      <h2 className="text-base font-semibold">{t('backups.empty.title')}</h2>
      <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('backups.empty.body')}</p>
    </div>
  );
}

function BackupsTable({
  runs,
  instances,
  formatter,
}: {
  runs: BackupRun[];
  instances: Map<string, Instance>;
  formatter: Intl.DateTimeFormat;
}) {
  const { t } = useTranslation();
  return (
    <div className="overflow-hidden rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)]">
      <table className="w-full text-sm">
        <thead className="bg-[var(--color-app)] text-xs tracking-wider text-[var(--color-muted-fg)] uppercase">
          <tr>
            <Th>{t('backups.columns.run_id')}</Th>
            <Th>{t('backups.columns.instance')}</Th>
            <Th>{t('backups.columns.mode')}</Th>
            <Th>{t('backups.columns.status')}</Th>
            <Th>{t('backups.columns.size')}</Th>
            <Th>{t('backups.columns.started_at')}</Th>
            <Th>{t('backups.columns.duration')}</Th>
            <Th>{t('backups.columns.triggered_by')}</Th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--color-border)]">
          {runs.map((run) => {
            const inst = instances.get(run.instance_id);
            return (
              <tr key={run.id} className="transition-colors hover:bg-[var(--color-muted)]/40">
                <Td>
                  <Link
                    to={`/backups/${run.id}`}
                    className="font-mono text-xs text-[var(--color-app-fg)] hover:underline"
                  >
                    {run.id}
                  </Link>
                </Td>
                <Td>
                  {inst ? (
                    <Link
                      to={`/instances/${inst.id}`}
                      className="font-medium text-[var(--color-app-fg)] hover:underline"
                    >
                      {inst.name}
                    </Link>
                  ) : (
                    <span className="font-mono text-[10px] text-[var(--color-muted-fg)]">
                      {run.instance_id}
                    </span>
                  )}
                </Td>
                <Td>
                  <span className="rounded-full bg-[var(--color-muted)] px-2 py-0.5 text-[10px] tracking-wider uppercase">
                    {run.mode}
                  </span>
                </Td>
                <Td>
                  <BackupStatusChip status={run.status} />
                </Td>
                <Td>
                  <span className="font-mono text-xs">{formatBytes(run.bytes_total)}</span>
                </Td>
                <Td>
                  <span className="text-xs text-[var(--color-muted-fg)]">
                    {run.started_at ? formatter.format(new Date(run.started_at)) : '—'}
                  </span>
                </Td>
                <Td>
                  <span className="font-mono text-xs">
                    {formatDuration(run.started_at, run.finished_at)}
                  </span>
                </Td>
                <Td>
                  <span className="text-xs text-[var(--color-muted-fg)]">{run.triggered_by}</span>
                </Td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Th({ children }: { children: React.ReactNode }) {
  return <th className="px-4 py-2 text-left font-medium">{children}</th>;
}

function Td({ children }: { children: React.ReactNode }) {
  return <td className="px-4 py-3 align-top">{children}</td>;
}
