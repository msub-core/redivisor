import { useMutation, useQuery } from '@tanstack/react-query';
import { ArrowLeft, ShieldCheck, ShieldAlert } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useParams } from 'react-router-dom';

import { BackupStatusChip } from '@/components/features/BackupStatusChip';
import {
  api,
  ApiError,
  type BackupArtifact,
  type BackupRun,
  type Instance,
  type VerifyResult,
  qk,
} from '@/lib/api';
import { formatBytes, formatDuration } from '@/lib/format';

export function BackupDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams<{ id: string }>();

  const run = useQuery<BackupRun, ApiError>({
    queryKey: qk.backups.detail(id),
    queryFn: () => api.backups.get(id),
    enabled: id.length > 0,
    // Auto-refresh while the run is in-flight so the dashboard
    // doesn't lie about state.
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      return status === 'queued' || status === 'running' ? 1000 : false;
    },
  });

  const instance = useQuery<Instance, ApiError>({
    queryKey: qk.instances.detail(run.data?.instance_id ?? ''),
    queryFn: () => api.instances.get(run.data!.instance_id),
    enabled: !!run.data?.instance_id,
  });

  if (!id) {
    return <Navigate to="/backups" replace />;
  }

  if (run.isPending) {
    return <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>;
  }

  if (run.error) {
    const notFound = run.error.status === 404;
    return (
      <div className="mx-auto max-w-2xl">
        <Link
          to="/backups"
          className="inline-flex items-center gap-1.5 text-sm text-[var(--color-muted-fg)] hover:underline"
        >
          <ArrowLeft size={14} aria-hidden="true" />
          {t('backups.detail.back')}
        </Link>
        <p className="mt-6 text-sm text-[var(--color-danger)]" role="alert">
          {notFound ? t('backups.detail.errors.not_found') : t('backups.detail.errors.load')}{' '}
          <span className="font-mono text-xs">[{run.error.code}]</span>
        </p>
      </div>
    );
  }

  const r = run.data;
  if (!r) return null;

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-6">
      <div>
        <Link
          to="/backups"
          className="inline-flex items-center gap-1.5 text-sm text-[var(--color-muted-fg)] hover:underline"
        >
          <ArrowLeft size={14} aria-hidden="true" />
          {t('backups.detail.back')}
        </Link>
        <header className="mt-3 flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 className="font-mono text-2xl font-semibold tracking-tight">{r.id}</h1>
            <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
              {instance.data ? (
                <Link to={`/instances/${instance.data.id}`} className="hover:underline">
                  {instance.data.name}
                </Link>
              ) : (
                <span className="font-mono">{r.instance_id}</span>
              )}
            </p>
          </div>
          <BackupStatusChip status={r.status} />
        </header>
      </div>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <h2 className="text-sm font-semibold tracking-wider text-[var(--color-muted-fg)] uppercase">
          {t('backups.detail.summary')}
        </h2>
        <dl className="mt-4 grid grid-cols-[10rem_1fr] gap-y-3 text-sm">
          <Row label={t('backups.detail.fields.mode')}>
            <span className="rounded-full bg-[var(--color-muted)] px-2 py-0.5 text-[10px] tracking-wider uppercase">
              {r.mode}
            </span>
          </Row>
          <Row label={t('backups.detail.fields.size')}>
            <span className="font-mono text-xs">{formatBytes(r.bytes_total)}</span>
          </Row>
          <Row label={t('backups.detail.fields.started_at')}>
            <TimeCell value={r.started_at} formatter={formatter} />
          </Row>
          <Row label={t('backups.detail.fields.finished_at')}>
            <TimeCell value={r.finished_at} formatter={formatter} />
          </Row>
          <Row label={t('backups.detail.fields.duration')}>
            <span className="font-mono text-xs">{formatDuration(r.started_at, r.finished_at)}</span>
          </Row>
          <Row label={t('backups.detail.fields.triggered_by')}>
            <span className="text-xs text-[var(--color-muted-fg)]">{r.triggered_by}</span>
          </Row>
          <Row label={t('backups.detail.fields.created_at')}>
            <span className="text-xs text-[var(--color-muted-fg)]">
              {formatter.format(new Date(r.created_at))}
            </span>
          </Row>
          {r.error_message && (
            <Row label={t('backups.detail.fields.error_message')}>
              <span className="text-xs break-all text-[var(--color-danger)]">
                {r.error_message}
              </span>
            </Row>
          )}
        </dl>
      </section>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <h2 className="text-sm font-semibold tracking-wider text-[var(--color-muted-fg)] uppercase">
          {t('backups.detail.artifacts.title')}
        </h2>

        {!r.artifacts || r.artifacts.length === 0 ? (
          <p className="mt-4 text-sm text-[var(--color-muted-fg)]">
            {t('backups.detail.artifacts.empty')}
          </p>
        ) : (
          <>
            <ArtifactsTable artifacts={r.artifacts} />
            <VerifyBlock runID={r.id} />
          </>
        )}
      </section>
    </div>
  );
}

function VerifyBlock({ runID }: { runID: string }) {
  const { t } = useTranslation();
  const verify = useMutation<VerifyResult, ApiError>({
    mutationFn: () => api.backups.verify(runID),
  });

  return (
    <div className="mt-4 flex flex-col gap-3">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs text-[var(--color-muted-fg)]">
          {t('backups.detail.verify.subtitle')}
        </p>
        <button
          type="button"
          onClick={() => verify.mutate()}
          disabled={verify.isPending}
          className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-border)] px-3 py-1.5 text-sm text-[var(--color-app-fg)] transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
        >
          <ShieldCheck size={14} aria-hidden="true" />
          {verify.isPending ? t('backups.detail.verify.running') : t('backups.detail.verify.action')}
        </button>
      </div>

      {verify.isError ? (
        <p className="text-sm text-[var(--color-danger)]" role="alert">
          {verify.error.code === 'artifact_missing'
            ? t('backups.detail.verify.errors.artifact_missing')
            : verify.error.code === 'storage_get_failed' || verify.error.code === 'storage_read_failed'
              ? t('backups.detail.verify.errors.storage')
              : (verify.error.message ?? t('backups.detail.verify.errors.generic'))}
        </p>
      ) : null}

      {verify.isSuccess ? (
        <div
          className={`rounded-md border p-3 text-sm ${
            verify.data.checksum_match
              ? 'border-[var(--color-success)]/40 bg-[var(--color-success)]/5 text-[var(--color-success)]'
              : 'border-[var(--color-danger)]/40 bg-[var(--color-danger)]/5 text-[var(--color-danger)]'
          }`}
        >
          <div className="flex items-center gap-2 font-medium">
            {verify.data.checksum_match ? (
              <ShieldCheck size={14} aria-hidden="true" />
            ) : (
              <ShieldAlert size={14} aria-hidden="true" />
            )}
            {verify.data.checksum_match
              ? t('backups.detail.verify.ok', { bytes: formatBytes(verify.data.read_bytes) })
              : t('backups.detail.verify.mismatch')}
          </div>
          {!verify.data.checksum_match ? (
            <dl className="mt-2 grid grid-cols-[6rem_1fr] gap-y-1 font-mono text-[10px]">
              <dt>expected</dt>
              <dd className="break-all">{verify.data.expected_sha256}</dd>
              <dt>computed</dt>
              <dd className="break-all">{verify.data.computed_sha256}</dd>
            </dl>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function ArtifactsTable({ artifacts }: { artifacts: BackupArtifact[] }) {
  const { t } = useTranslation();
  return (
    <div className="mt-4 overflow-hidden rounded-lg border border-[var(--color-border)]">
      <table className="w-full text-sm">
        <thead className="bg-[var(--color-app)] text-xs tracking-wider text-[var(--color-muted-fg)] uppercase">
          <tr>
            <Th>{t('backups.detail.artifacts.columns.object_key')}</Th>
            <Th>{t('backups.detail.artifacts.columns.storage')}</Th>
            <Th>{t('backups.detail.artifacts.columns.size')}</Th>
            <Th>{t('backups.detail.artifacts.columns.compression')}</Th>
            <Th>{t('backups.detail.artifacts.columns.checksum')}</Th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--color-border)]">
          {artifacts.map((a) => (
            <tr key={a.id}>
              <Td>
                <span className="font-mono text-xs break-all">{a.object_key}</span>
              </Td>
              <Td>
                <span className="rounded-full bg-[var(--color-muted)] px-2 py-0.5 text-[10px] tracking-wider uppercase">
                  {a.storage_kind}
                </span>
              </Td>
              <Td>
                <span className="font-mono text-xs">{formatBytes(a.size_bytes)}</span>
              </Td>
              <Td>
                <span className="text-xs">{a.compression}</span>
              </Td>
              <Td>
                <code className="font-mono text-[10px] break-all text-[var(--color-muted-fg)]">
                  {a.checksum_algo}:{a.checksum_hex}
                </code>
              </Td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="contents">
      <dt className="text-[var(--color-muted-fg)]">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function TimeCell({ value, formatter }: { value?: string; formatter: Intl.DateTimeFormat }) {
  if (!value) return <span className="text-[var(--color-muted-fg)]">—</span>;
  return (
    <span className="text-xs text-[var(--color-muted-fg)]">
      {formatter.format(new Date(value))}
    </span>
  );
}

function Th({ children }: { children: React.ReactNode }) {
  return <th className="px-4 py-2 text-left font-medium">{children}</th>;
}

function Td({ children }: { children: React.ReactNode }) {
  return <td className="px-4 py-3 align-top">{children}</td>;
}
