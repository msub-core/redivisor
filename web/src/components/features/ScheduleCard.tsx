import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Clock, Save, Trash2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { api, ApiError, type Schedule, qk } from '@/lib/api';

// Common cron presets the operator can click to fill the input.
// Kept small on purpose — the goal is to nudge people toward typical
// backup cadences without trying to be a full cron-editor UI.
const PRESETS: Array<{ key: string; expr: string }> = [
  { key: 'hourly', expr: '0 * * * *' },
  { key: 'every_6h', expr: '0 */6 * * *' },
  { key: 'daily_2am', expr: '0 2 * * *' },
  { key: 'weekly_sun', expr: '0 3 * * 0' },
];

export function ScheduleCard({ instanceID }: { instanceID: string }) {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();

  const detail = useQuery<Schedule, ApiError>({
    queryKey: qk.schedules.detail(instanceID),
    queryFn: () => api.schedules.get(instanceID),
    enabled: instanceID.length > 0,
    // 404 is a perfectly valid state ("no schedule yet"), so don't
    // retry it.
    retry: (failureCount, err) => failureCount < 1 && err.code !== 'not_found',
  });

  const [cronExpr, setCronExpr] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [dirty, setDirty] = useState(false);

  // Hydrate the form from the backend, but never overwrite the
  // operator's in-progress edits.
  useEffect(() => {
    if (dirty) return;
    if (detail.data) {
      setCronExpr(detail.data.cron_expr);
      setEnabled(detail.data.enabled);
    } else if (detail.error?.code === 'not_found') {
      setCronExpr('');
      setEnabled(true);
    }
  }, [detail.data, detail.error, dirty]);

  const save = useMutation({
    mutationFn: () =>
      api.schedules.upsert(instanceID, { cron_expr: cronExpr.trim(), enabled }),
    onSuccess: (next) => {
      queryClient.setQueryData(qk.schedules.detail(instanceID), next);
      setDirty(false);
    },
  });

  const remove = useMutation({
    mutationFn: () => api.schedules.remove(instanceID),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: qk.schedules.detail(instanceID) });
      setCronExpr('');
      setEnabled(true);
      setDirty(false);
    },
  });

  const hasExisting = detail.data !== undefined && detail.error === null;
  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">{t('schedule.title')}</h2>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('schedule.subtitle')}</p>
        </div>
        {hasExisting && detail.data!.next_run_at ? (
          <div className="flex items-center gap-1.5 rounded-md border border-[var(--color-border)] px-2 py-1 text-xs text-[var(--color-muted-fg)]">
            <Clock size={12} aria-hidden="true" />
            <span>
              {t('schedule.next')}: {formatter.format(new Date(detail.data!.next_run_at))}
            </span>
          </div>
        ) : null}
      </div>

      <form
        className="mt-4 flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!cronExpr.trim()) return;
          save.mutate();
        }}
      >
        <div className="flex flex-wrap items-end gap-2">
          {PRESETS.map((p) => (
            <button
              key={p.key}
              type="button"
              onClick={() => {
                setCronExpr(p.expr);
                setDirty(true);
              }}
              className="rounded-md border border-[var(--color-border)] px-2 py-1 text-xs text-[var(--color-muted-fg)] hover:bg-[var(--color-muted)] hover:text-[var(--color-app-fg)]"
            >
              {t(`schedule.presets.${p.key}`)} <span className="font-mono">({p.expr})</span>
            </button>
          ))}
        </div>

        <label className="flex flex-col gap-1 text-xs text-[var(--color-muted-fg)]">
          <span>{t('schedule.fields.cron_expr')}</span>
          <input
            type="text"
            value={cronExpr}
            onChange={(e) => {
              setCronExpr(e.target.value);
              setDirty(true);
            }}
            placeholder="0 2 * * *"
            className="rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] px-3 py-2 font-mono text-sm focus:border-[var(--color-accent)] focus:outline-none"
          />
          <span className="text-[10px]">{t('schedule.fields.cron_expr_hint')}</span>
        </label>

        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => {
              setEnabled(e.target.checked);
              setDirty(true);
            }}
          />
          <span>{t('schedule.fields.enabled')}</span>
        </label>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="submit"
            disabled={!cronExpr.trim() || save.isPending}
            className="inline-flex items-center gap-1.5 rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            <Save size={14} aria-hidden="true" />
            {save.isPending
              ? t('schedule.actions.saving')
              : hasExisting
                ? t('schedule.actions.update')
                : t('schedule.actions.create')}
          </button>
          {hasExisting ? (
            <button
              type="button"
              onClick={() => remove.mutate()}
              disabled={remove.isPending}
              className="inline-flex items-center gap-1.5 rounded-md border border-[var(--color-danger)]/40 px-3 py-1.5 text-sm text-[var(--color-danger)] transition-opacity enabled:hover:bg-[var(--color-danger)]/10 disabled:opacity-50"
            >
              <Trash2 size={14} aria-hidden="true" />
              {remove.isPending ? t('schedule.actions.removing') : t('schedule.actions.remove')}
            </button>
          ) : null}
        </div>

        {save.isError ? (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {(save.error as ApiError | undefined)?.code === 'validation_failed'
              ? t('schedule.errors.invalid_cron')
              : ((save.error as ApiError | undefined)?.message ?? t('schedule.errors.generic'))}
          </p>
        ) : null}
      </form>

      {hasExisting && detail.data!.last_run_at ? (
        <div className="mt-5 rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] p-3 text-xs">
          <p className="font-medium text-[var(--color-muted-fg)]">
            {t('schedule.last_run.title')}
          </p>
          <dl className="mt-2 grid grid-cols-[8rem_1fr] gap-y-1">
            <dt className="text-[var(--color-muted-fg)]">{t('schedule.last_run.when')}</dt>
            <dd>{formatter.format(new Date(detail.data!.last_run_at))}</dd>
            <dt className="text-[var(--color-muted-fg)]">{t('schedule.last_run.status')}</dt>
            <dd
              className={
                detail.data!.last_run_status === 'failed' ? 'text-[var(--color-danger)]' : ''
              }
            >
              {detail.data!.last_run_status}
            </dd>
            {detail.data!.last_run_error ? (
              <>
                <dt className="text-[var(--color-muted-fg)]">{t('schedule.last_run.error')}</dt>
                <dd className="break-all text-[var(--color-danger)]">
                  {detail.data!.last_run_error}
                </dd>
              </>
            ) : null}
          </dl>
        </div>
      ) : null}
    </section>
  );
}
