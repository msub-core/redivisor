import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom';

import { CommandStatsCard } from '@/components/features/CommandStatsCard';
import { DeleteInstanceDialog } from '@/components/features/DeleteInstanceDialog';
import { EditInstanceDialog } from '@/components/features/EditInstanceDialog';
import { KeyBrowser } from '@/components/features/KeyBrowser';
import { RetentionCard } from '@/components/features/RetentionCard';
import { ScheduleCard } from '@/components/features/ScheduleCard';
import { SlowLogCard } from '@/components/features/SlowLogCard';
import { api, ApiError, type BackupRunResult, type Instance, type PingResult, qk } from '@/lib/api';
import { formatBytes } from '@/lib/format';

export function InstanceDetailPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { id = '' } = useParams<{ id: string }>();

  const [showDelete, setShowDelete] = useState(false);
  const [showEdit, setShowEdit] = useState(false);

  const detail = useQuery<Instance, ApiError>({
    queryKey: qk.instances.detail(id),
    queryFn: () => api.instances.get(id),
    enabled: id.length > 0,
  });

  const ping = useMutation({
    mutationFn: () => api.instances.ping(id),
  });

  const backup = useMutation({
    mutationFn: () => api.backups.runForInstance(id, { triggered_by: 'web' }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: qk.backups.all() });
    },
  });

  if (!id) {
    return <Navigate to="/instances" replace />;
  }

  if (detail.isPending) {
    return <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>;
  }

  if (detail.error) {
    const notFound = detail.error.status === 404;
    return (
      <div className="mx-auto max-w-2xl">
        <Link
          to="/instances"
          className="inline-flex items-center gap-1.5 text-sm text-[var(--color-muted-fg)] hover:underline"
        >
          <ArrowLeft size={14} aria-hidden="true" />
          {t('instances.detail.back')}
        </Link>
        <p className="mt-6 text-sm text-[var(--color-danger)]" role="alert">
          {notFound ? t('instances.detail.errors.not_found') : t('instances.detail.errors.load')}{' '}
          <span className="font-mono text-xs">[{detail.error.code}]</span>
        </p>
      </div>
    );
  }

  const inst = detail.data;
  if (!inst) return null;

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-6">
      <div>
        <Link
          to="/instances"
          className="inline-flex items-center gap-1.5 text-sm text-[var(--color-muted-fg)] hover:underline"
        >
          <ArrowLeft size={14} aria-hidden="true" />
          {t('instances.detail.back')}
        </Link>
        <header className="mt-3 flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">{inst.name}</h1>
            <p className="mt-1 font-mono text-xs text-[var(--color-muted-fg)]">{inst.id}</p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setShowEdit(true)}
              className="rounded-md border border-[var(--color-border)] bg-transparent px-3 py-1.5 text-sm text-[var(--color-app-fg)] hover:bg-[var(--color-muted)]"
            >
              {t('instances.detail.edit.action')}
            </button>
            <button
              type="button"
              onClick={() => setShowDelete(true)}
              className="rounded-md border border-[var(--color-danger)]/40 bg-transparent px-3 py-1.5 text-sm text-[var(--color-danger)] hover:bg-[var(--color-danger)]/10"
            >
              {t('instances.detail.delete.action')}
            </button>
          </div>
        </header>
      </div>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <h2 className="text-sm font-semibold tracking-wider text-[var(--color-muted-fg)] uppercase">
          {t('instances.detail.summary')}
        </h2>
        <dl className="mt-4 grid grid-cols-[10rem_1fr] gap-y-3 text-sm">
          <Row label={t('instances.detail.fields.topology')}>
            <span className="rounded-full bg-[var(--color-muted)] px-2 py-0.5 text-[10px] tracking-wider uppercase">
              {inst.topology}
            </span>
          </Row>
          <Row label={t('instances.detail.fields.address')}>
            <span className="font-mono text-xs">{inst.address}</span>
          </Row>
          <Row label={t('instances.detail.fields.tags')}>
            {inst.tags.length === 0 ? (
              <span className="text-[var(--color-muted-fg)]">—</span>
            ) : (
              <div className="flex flex-wrap gap-1">
                {inst.tags.map((tag) => (
                  <span
                    key={tag}
                    className="rounded-full border border-[var(--color-border)] px-2 py-0.5 text-[10px]"
                  >
                    {tag}
                  </span>
                ))}
              </div>
            )}
          </Row>
          <Row label={t('instances.detail.fields.created_at')}>
            <span className="text-xs text-[var(--color-muted-fg)]">
              {formatter.format(new Date(inst.created_at))}
            </span>
          </Row>
          <Row label={t('instances.detail.fields.updated_at')}>
            <span className="text-xs text-[var(--color-muted-fg)]">
              {formatter.format(new Date(inst.updated_at))}
            </span>
          </Row>
        </dl>
      </section>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold">{t('instances.detail.ping.title')}</h2>
            <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
              {t('instances.detail.ping.subtitle')}
            </p>
          </div>
          <button
            type="button"
            onClick={() => ping.mutate()}
            disabled={ping.isPending}
            className="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            {ping.isPending
              ? t('instances.detail.ping.running')
              : t('instances.detail.ping.action')}
          </button>
        </div>

        <PingResultBlock state={ping} />
      </section>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-base font-semibold">{t('backups.title')}</h2>
            <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('backups.subtitle')}</p>
          </div>
          <button
            type="button"
            onClick={() => backup.mutate()}
            disabled={backup.isPending}
            className="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            {backup.isPending ? t('backups.actions.running') : t('backups.actions.run')}
          </button>
        </div>

        <BackupRunResultBlock state={backup} />
      </section>

      <ScheduleCard instanceID={inst.id} />

      <RetentionCard instanceID={inst.id} />

      <KeyBrowser instanceID={inst.id} />

      <CommandStatsCard instanceID={inst.id} />

      <SlowLogCard instanceID={inst.id} />

      <EditInstanceDialog
        open={showEdit}
        onClose={() => setShowEdit(false)}
        onUpdated={() => setShowEdit(false)}
        instance={inst}
      />

      <DeleteInstanceDialog
        open={showDelete}
        onClose={() => setShowDelete(false)}
        onDeleted={() => navigate('/instances', { replace: true })}
        instance={{ id: inst.id, name: inst.name }}
      />
    </div>
  );
}

function PingResultBlock({
  state,
}: {
  state: {
    data: PingResult | undefined;
    error: unknown;
    isIdle: boolean;
    isSuccess: boolean;
    isError: boolean;
  };
}) {
  const { t } = useTranslation();

  if (state.isIdle) return null;

  if (state.isError) {
    const err = state.error;
    let message = t('instances.detail.ping.errors.generic');
    if (err instanceof ApiError) {
      switch (err.code) {
        case 'connect_failed':
          message = t('instances.detail.ping.errors.connect_failed');
          break;
        case 'ping_failed':
          message = t('instances.detail.ping.errors.ping_failed');
          break;
        case 'info_failed':
          message = t('instances.detail.ping.errors.info_failed');
          break;
        default:
          message = err.message || message;
      }
    }
    return (
      <p className="mt-4 text-sm text-[var(--color-danger)]" role="alert">
        {message}
      </p>
    );
  }

  if (state.isSuccess && state.data) {
    const rows: Array<[string, string]> = [
      [t('instances.detail.ping.fields.ping'), state.data.ping],
    ];
    const order: Array<keyof PingResult['info']> = [
      'redis_version',
      'redis_mode',
      'role',
      'uptime_in_seconds',
      'connected_clients',
    ];
    for (const k of order) {
      const v = state.data.info[k];
      if (v) {
        rows.push([t(`instances.detail.ping.fields.${k}`), v]);
      }
    }
    return (
      <div className="mt-4 rounded-lg border border-[var(--color-success)]/30 bg-[var(--color-success)]/5 p-4">
        <p className="mb-3 text-xs font-semibold tracking-wider text-[var(--color-success)] uppercase">
          {t('instances.detail.ping.ok')}
        </p>
        <dl className="grid grid-cols-[10rem_1fr] gap-y-2 text-sm">
          {rows.map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-[var(--color-muted-fg)]">{label}</dt>
              <dd className="font-mono text-xs">{value}</dd>
            </div>
          ))}
        </dl>
      </div>
    );
  }

  return null;
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="contents">
      <dt className="text-[var(--color-muted-fg)]">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function BackupRunResultBlock({
  state,
}: {
  state: {
    data: BackupRunResult | undefined;
    error: unknown;
    isIdle: boolean;
    isSuccess: boolean;
    isError: boolean;
  };
}) {
  const { t } = useTranslation();
  if (state.isIdle) return null;

  if (state.isError) {
    const err = state.error;
    let message = t('backups.run.errors.generic');
    if (err instanceof ApiError) {
      switch (err.code) {
        case 'backup_failed':
          message = err.message || t('backups.run.errors.backup_failed');
          break;
        case 'not_found':
          message = t('backups.run.errors.not_found');
          break;
        default:
          message = err.message || message;
      }
    }
    return (
      <p className="mt-4 text-sm text-[var(--color-danger)]" role="alert">
        {message}
      </p>
    );
  }

  if (state.isSuccess && state.data) {
    return (
      <div className="mt-4 rounded-lg border border-[var(--color-success)]/30 bg-[var(--color-success)]/5 p-4 text-sm">
        <p className="font-medium text-[var(--color-success)]">
          {t('backups.run.success', { runId: state.data.run_id })}
        </p>
        <dl className="mt-3 grid grid-cols-[10rem_1fr] gap-y-2">
          <dt className="text-[var(--color-muted-fg)]">{t('backups.detail.fields.size')}</dt>
          <dd className="font-mono text-xs">{formatBytes(state.data.size_bytes)}</dd>
          <dt className="text-[var(--color-muted-fg)]">
            {t('backups.detail.artifacts.columns.object_key')}
          </dt>
          <dd className="font-mono text-xs break-all">{state.data.object_key}</dd>
          <dt className="text-[var(--color-muted-fg)]">
            {t('backups.detail.artifacts.columns.checksum')}
          </dt>
          <dd className="font-mono text-xs break-all">{state.data.checksum}</dd>
        </dl>
      </div>
    );
  }

  return null;
}
