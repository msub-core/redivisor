import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Eye, Save, Trash2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  api,
  ApiError,
  type RetentionPolicy,
  type RetentionPreview,
  qk,
} from '@/lib/api';

// RetentionCard lets the operator set per-instance GFS rotation
// (keep N daily / weekly / monthly snapshots), preview the effect of
// any policy without committing, and remove the row entirely.
export function RetentionCard({ instanceID }: { instanceID: string }) {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();

  const detail = useQuery<RetentionPolicy, ApiError>({
    queryKey: qk.retention.detail(instanceID),
    queryFn: () => api.retention.get(instanceID),
    enabled: instanceID.length > 0,
    retry: (failureCount, err) => failureCount < 1 && err.code !== 'not_found',
  });

  // Defaults mirror the backend column defaults so the form on an
  // un-configured instance lines up with what PUT would persist.
  const [keepDaily, setKeepDaily] = useState(7);
  const [keepWeekly, setKeepWeekly] = useState(4);
  const [keepMonthly, setKeepMonthly] = useState(12);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    if (dirty) return;
    if (detail.data) {
      setKeepDaily(detail.data.keep_daily);
      setKeepWeekly(detail.data.keep_weekly);
      setKeepMonthly(detail.data.keep_monthly);
    }
  }, [detail.data, dirty]);

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });

  const save = useMutation({
    mutationFn: () =>
      api.retention.upsert(instanceID, {
        keep_daily: keepDaily,
        keep_weekly: keepWeekly,
        keep_monthly: keepMonthly,
      }),
    onSuccess: (next) => {
      queryClient.setQueryData(qk.retention.detail(instanceID), next);
      setDirty(false);
      setPreview(null);
    },
  });

  const remove = useMutation({
    mutationFn: () => api.retention.remove(instanceID),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: qk.retention.detail(instanceID) });
      setDirty(false);
      setPreview(null);
    },
  });

  const [preview, setPreview] = useState<RetentionPreview | null>(null);
  const previewMutation = useMutation({
    mutationFn: () =>
      api.retention.preview(instanceID, {
        keep_daily: keepDaily,
        keep_weekly: keepWeekly,
        keep_monthly: keepMonthly,
      }),
    onSuccess: setPreview,
  });

  const hasExisting = detail.data !== undefined && detail.error === null;
  const zeroPolicy = keepDaily === 0 && keepWeekly === 0 && keepMonthly === 0;

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">{t('retention.title')}</h2>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('retention.subtitle')}</p>
        </div>
      </div>

      <form
        className="mt-4 flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (zeroPolicy) return;
          save.mutate();
        }}
      >
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <NumField
            label={t('retention.fields.keep_daily')}
            hint={t('retention.fields.keep_daily_hint')}
            value={keepDaily}
            onChange={(v) => {
              setKeepDaily(v);
              setDirty(true);
              setPreview(null);
            }}
          />
          <NumField
            label={t('retention.fields.keep_weekly')}
            hint={t('retention.fields.keep_weekly_hint')}
            value={keepWeekly}
            onChange={(v) => {
              setKeepWeekly(v);
              setDirty(true);
              setPreview(null);
            }}
          />
          <NumField
            label={t('retention.fields.keep_monthly')}
            hint={t('retention.fields.keep_monthly_hint')}
            value={keepMonthly}
            onChange={(v) => {
              setKeepMonthly(v);
              setDirty(true);
              setPreview(null);
            }}
          />
        </div>

        {zeroPolicy ? (
          <p className="text-xs text-[var(--color-danger)]">{t('retention.errors.zero_policy')}</p>
        ) : null}

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => previewMutation.mutate()}
            disabled={zeroPolicy || previewMutation.isPending}
            className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-border)] px-3 py-1.5 text-sm text-[var(--color-app-fg)] transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            <Eye size={14} aria-hidden="true" />
            {previewMutation.isPending
              ? t('retention.actions.previewing')
              : t('retention.actions.preview')}
          </button>
          <button
            type="submit"
            disabled={zeroPolicy || save.isPending}
            className="inline-flex items-center gap-1.5 rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            <Save size={14} aria-hidden="true" />
            {save.isPending
              ? t('retention.actions.saving')
              : hasExisting
                ? t('retention.actions.update')
                : t('retention.actions.create')}
          </button>
          {hasExisting ? (
            <button
              type="button"
              onClick={() => remove.mutate()}
              disabled={remove.isPending}
              className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-danger)]/40 px-3 py-1.5 text-sm text-[var(--color-danger)] transition-opacity enabled:hover:bg-[var(--color-danger)]/10 disabled:opacity-50"
            >
              <Trash2 size={14} aria-hidden="true" />
              {remove.isPending ? t('retention.actions.removing') : t('retention.actions.remove')}
            </button>
          ) : null}
        </div>

        {save.isError ? (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {(save.error as ApiError | undefined)?.message ?? t('retention.errors.generic')}
          </p>
        ) : null}
      </form>

      {preview ? (
        <div className="mt-5 rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] p-4">
          <p className="text-sm font-medium">
            {t('retention.preview.summary', {
              kept: preview.kept,
              drop: preview.would_drop,
              considered: preview.considered,
            })}
          </p>
          {preview.decisions.length === 0 ? (
            <p className="mt-3 text-xs text-[var(--color-muted-fg)]">
              {t('retention.preview.empty')}
            </p>
          ) : (
            <table className="mt-3 w-full table-fixed border-collapse text-xs">
              <thead>
                <tr className="border-b border-[var(--color-border)] text-left text-[10px] tracking-wider text-[var(--color-muted-fg)] uppercase">
                  <th className="w-28 py-1">{t('retention.preview.columns.when')}</th>
                  <th className="py-1">{t('retention.preview.columns.run')}</th>
                  <th className="w-32 py-1 text-right">
                    {t('retention.preview.columns.reason')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {preview.decisions.map((d) => (
                  <tr
                    key={d.run_id}
                    className="border-b border-[var(--color-border)]/40 last:border-b-0"
                  >
                    <td className="py-1 text-[var(--color-muted-fg)]">
                      {formatter.format(new Date(d.created_at))}
                    </td>
                    <td className="truncate py-1 font-mono">{d.run_id}</td>
                    <td className="py-1 text-right">
                      <ReasonChip reason={d.reason} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      ) : null}
    </section>
  );
}

function NumField({
  label,
  hint,
  value,
  onChange,
}: {
  label: string;
  hint: string;
  value: number;
  onChange: (v: number) => void;
}) {
  return (
    <label className="flex flex-col gap-1 text-xs text-[var(--color-muted-fg)]">
      <span>{label}</span>
      <input
        type="number"
        min={0}
        value={value}
        onChange={(e) => onChange(Math.max(0, Number(e.target.value)))}
        className="rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] px-3 py-1.5 text-sm focus:border-[var(--color-accent)] focus:outline-none"
      />
      <span className="text-[10px]">{hint}</span>
    </label>
  );
}

function ReasonChip({ reason }: { reason: string }) {
  const { t } = useTranslation();
  const map: Record<string, string> = {
    kept_daily: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
    kept_weekly: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300',
    kept_monthly: 'bg-violet-500/15 text-violet-700 dark:text-violet-300',
    delete: 'bg-rose-500/15 text-rose-700 dark:text-rose-300',
  };
  return (
    <span
      className={`inline-block rounded-full px-2 py-0.5 text-[10px] tracking-wider uppercase ${
        map[reason] ?? 'bg-[var(--color-muted)] text-[var(--color-muted-fg)]'
      }`}
    >
      {t(`retention.preview.reasons.${reason}`)}
    </span>
  );
}
