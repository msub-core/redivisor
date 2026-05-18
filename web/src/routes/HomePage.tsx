import { useQueries, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';

import { BackupStatusChip } from '@/components/features/BackupStatusChip';
import { Card, CardBody, CardHeader } from '@/components/ui/Card';
import { Chip } from '@/components/ui/Chip';
import { DataTable } from '@/components/ui/DataTable';
import { EmptyState } from '@/components/ui/EmptyState';
import { ErrorState } from '@/components/ui/ErrorState';
import { PageHeader } from '@/components/ui/PageHeader';
import { StatGrid } from '@/components/ui/StatGrid';
import {
  api,
  type ApiError,
  type BackupRun,
  type Instance,
  qk,
  type Schedule,
  type VersionInfo,
} from '@/lib/api';
import { formatBytes, formatDuration } from '@/lib/format';

export function HomePage() {
  const { t, i18n } = useTranslation();

  const instancesQ = useQuery<Instance[], ApiError>({
    queryKey: qk.instances.list(),
    queryFn: api.instances.list,
  });
  const instances = instancesQ.data ?? [];

  const backupsQ = useQuery<BackupRun[], ApiError>({
    queryKey: qk.backups.list(),
    queryFn: () => api.backups.list({ limit: 100 }),
  });
  const backups = backupsQ.data ?? [];

  // Per-instance schedule fan-out. There is no list endpoint yet, so we
  // issue one GET per known instance and aggregate client-side. Cheap
  // for the operator's typical few instances; if this grows large the
  // right move is to add /api/v1/schedules on the backend.
  const scheduleQs = useQueries({
    queries: instances.map((inst) => ({
      queryKey: qk.schedules.detail(inst.id),
      queryFn: () => api.schedules.get(inst.id),
      retry: false,
    })),
  });
  const schedules = scheduleQs
    .map((q, i) => ({ instance: instances[i], data: q.data }))
    .filter((s): s is { instance: Instance; data: Schedule } =>
      Boolean(s.instance && s.data),
    );
  const activeSchedules = schedules
    .filter(({ data }) => data.enabled)
    .sort((a, b) => {
      const ax = a.data.next_run_at ? new Date(a.data.next_run_at).getTime() : Infinity;
      const bx = b.data.next_run_at ? new Date(b.data.next_run_at).getTime() : Infinity;
      return ax - bx;
    });

  const instanceById = new Map(instances.map((i) => [i.id, i]));
  const recentBackups = backups.slice(0, 5);
  const lastBackup = backups.find((b) => b.started_at);

  const versionQ = useQuery<VersionInfo, ApiError>({
    queryKey: qk.version(),
    queryFn: api.version,
  });

  const dateTimeFmt = new Intl.DateTimeFormat(i18n.language, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-6">
      <PageHeader title={t('home.title')} description={t('home.subtitle')} />

      <Card>
        <StatGrid
          items={[
            {
              label: t('home.kpi.instances'),
              value: instancesQ.isPending ? '—' : instances.length.toString(),
            },
            {
              label: t('home.kpi.active_schedules'),
              value: scheduleQs.some((q) => q.isPending)
                ? '—'
                : activeSchedules.length.toString(),
              tone: 'accent',
            },
            {
              label: t('home.kpi.total_backups'),
              value: backupsQ.isPending ? '—' : backups.length.toString(),
            },
            {
              label: t('home.kpi.last_backup'),
              value: backupsQ.isPending
                ? '—'
                : lastBackup?.started_at
                  ? formatRelative(lastBackup.started_at, t)
                  : t('home.kpi.never'),
              tone: lastBackup?.status === 'failed' ? 'danger' : 'neutral',
            },
          ]}
        />
      </Card>

      <Card>
        <CardHeader
          title={t('home.recent_backups.title')}
          subtitle={t('home.recent_backups.subtitle')}
          actions={
            <Link
              to="/backups"
              className="text-xs font-medium text-[var(--color-accent)] hover:underline"
            >
              {t('home.recent_backups.view_all')}
            </Link>
          }
        />
        {backupsQ.isError ? (
          <ErrorState title={t('home.recent_backups.error')} code={backupsQ.error.code} />
        ) : (
          <DataTable<BackupRun>
            rowKey={(r) => r.id}
            rows={recentBackups}
            empty={
              <EmptyState
                title={t('home.recent_backups.empty.title')}
                description={t('home.recent_backups.empty.description')}
              />
            }
            columns={[
              {
                key: 'started',
                header: t('home.recent_backups.columns.started'),
                cell: (r) => (
                  <span className="font-mono text-xs text-[var(--color-app-fg)]">
                    {r.started_at ? dateTimeFmt.format(new Date(r.started_at)) : '—'}
                  </span>
                ),
              },
              {
                key: 'instance',
                header: t('home.recent_backups.columns.instance'),
                cell: (r) => (
                  <Link
                    to={`/instances/${r.instance_id}`}
                    className="text-sm text-[var(--color-app-fg)] hover:text-[var(--color-accent)]"
                  >
                    {instanceById.get(r.instance_id)?.name ?? r.instance_id}
                  </Link>
                ),
              },
              {
                key: 'size',
                header: t('home.recent_backups.columns.size'),
                width: 'w-24',
                align: 'right',
                cell: (r) => (
                  <span className="font-mono text-xs">{formatBytes(r.bytes_total)}</span>
                ),
              },
              {
                key: 'duration',
                header: t('home.recent_backups.columns.duration'),
                width: 'w-24',
                align: 'right',
                cell: (r) => (
                  <span className="font-mono text-xs">
                    {formatDuration(r.started_at, r.finished_at)}
                  </span>
                ),
              },
              {
                key: 'status',
                header: t('home.recent_backups.columns.status'),
                width: 'w-28',
                cell: (r) => <BackupStatusChip status={r.status} />,
              },
            ]}
          />
        )}
      </Card>

      <Card>
        <CardHeader
          title={t('home.schedules.title')}
          subtitle={t('home.schedules.subtitle')}
        />
        {activeSchedules.length === 0 ? (
          <EmptyState
            title={t('home.schedules.empty.title')}
            description={t('home.schedules.empty.description')}
          />
        ) : (
          <ul className="divide-y divide-[var(--color-border)]">
            {activeSchedules.map(({ instance, data }) => (
              <li key={instance.id} className="flex items-center justify-between gap-3 px-5 py-3">
                <Link
                  to={`/instances/${instance.id}`}
                  className="min-w-0 flex-1 truncate text-sm text-[var(--color-app-fg)] hover:text-[var(--color-accent)]"
                >
                  {instance.name}
                </Link>
                <code className="font-mono text-xs text-[var(--color-muted-fg)]">
                  {data.cron_expr}
                </code>
                <Chip tone={data.next_run_at ? 'accent' : 'neutral'}>
                  {data.next_run_at
                    ? `${t('home.schedules.next_run')} · ${dateTimeFmt.format(new Date(data.next_run_at))}`
                    : t('home.kpi.never')}
                </Chip>
              </li>
            ))}
          </ul>
        )}
      </Card>

      {versionQ.data ? <SystemSection info={versionQ.data} /> : null}
    </div>
  );
}

function SystemSection({ info }: { info: VersionInfo }) {
  const { t } = useTranslation();
  return (
    <Card>
      <CardHeader title={t('home.system.title')} />
      <CardBody>
        <dl className="grid grid-cols-[8rem_1fr] gap-y-2 text-sm">
          {(
            [
              ['version', info.version],
              ['commit', info.commit],
              ['build', info.build_date],
              ['go', info.go_version],
              ['platform', `${info.os}/${info.arch}`],
            ] as const
          ).map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-[var(--color-muted-fg)]">{k}</dt>
              <dd className="font-mono text-xs break-all text-[var(--color-app-fg)]">{v}</dd>
            </div>
          ))}
        </dl>
      </CardBody>
    </Card>
  );
}

// formatRelative renders an "N min ago" / "N hr ago" style string,
// translated. Smallest unit is "just now" (< 60s).
function formatRelative(iso: string, t: (k: string, params?: Record<string, unknown>) => string): string {
  const diffMs = Date.now() - new Date(iso).getTime();
  const seconds = Math.max(0, Math.floor(diffMs / 1000));
  if (seconds < 60) return t('home.kpi.just_now');
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return t('home.kpi.minutes_ago', { n: minutes });
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t('home.kpi.hours_ago', { n: hours });
  const days = Math.floor(hours / 24);
  return t('home.kpi.days_ago', { n: days });
}
