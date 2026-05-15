import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';

import { api, ApiError, type Instance } from '@/lib/api';
import { CreateInstanceDialog } from '@/components/CreateInstanceDialog';

export function InstancesPage() {
  const { t } = useTranslation();
  const [showCreate, setShowCreate] = useState(false);

  const { data, error, isPending, refetch, isFetching } = useQuery<Instance[], ApiError>({
    queryKey: ['instances'],
    queryFn: api.instances.list,
  });

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('instances.title')}</h1>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
            {t('instances.subtitle')}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => refetch()}
            disabled={isFetching}
            className="rounded-md border border-[var(--color-border)] bg-transparent px-3 py-1.5 text-sm text-[var(--color-app-fg)] enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            {t('instances.actions.refresh')}
          </button>
          <button
            type="button"
            onClick={() => setShowCreate(true)}
            className="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] hover:opacity-90"
          >
            {t('instances.actions.new')}
          </button>
        </div>
      </header>

      {isPending && (
        <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
      )}

      {error && (
        <p className="text-sm text-[var(--color-danger)]" role="alert">
          {t('instances.errors.load')}{' '}
          <span className="font-mono text-xs">[{error.code}]</span>
        </p>
      )}

      {data && data.length === 0 && (
        <EmptyState onAdd={() => setShowCreate(true)} />
      )}

      {data && data.length > 0 && <InstancesTable items={data} />}

      <CreateInstanceDialog
        open={showCreate}
        onClose={() => setShowCreate(false)}
        onCreated={() => setShowCreate(false)}
      />
    </div>
  );
}

function EmptyState({ onAdd }: { onAdd: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="rounded-xl border border-dashed border-[var(--color-border)] bg-[var(--color-surface)] p-12 text-center">
      <h2 className="text-base font-semibold">{t('instances.empty.title')}</h2>
      <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
        {t('instances.empty.body')}
      </p>
      <button
        type="button"
        onClick={onAdd}
        className="mt-4 rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)] hover:opacity-90"
      >
        {t('instances.empty.cta')}
      </button>
    </div>
  );
}

function InstancesTable({ items }: { items: Instance[] }) {
  const { t, i18n } = useTranslation();
  const formatter = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  return (
    <div className="overflow-hidden rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)]">
      <table className="w-full text-sm">
        <thead className="bg-[var(--color-app)] text-xs uppercase tracking-wider text-[var(--color-muted-fg)]">
          <tr>
            <Th>{t('instances.columns.name')}</Th>
            <Th>{t('instances.columns.topology')}</Th>
            <Th>{t('instances.columns.address')}</Th>
            <Th>{t('instances.columns.tags')}</Th>
            <Th>{t('instances.columns.created_at')}</Th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--color-border)]">
          {items.map((inst) => (
            <tr key={inst.id} className="transition-colors hover:bg-[var(--color-muted)]/40">
              <Td>
                <Link
                  to={`/instances/${inst.id}`}
                  className="font-medium text-[var(--color-app-fg)] hover:underline"
                >
                  {inst.name}
                </Link>
                <div className="font-mono text-[10px] text-[var(--color-muted-fg)]">
                  {inst.id}
                </div>
              </Td>
              <Td>
                <span className="rounded-full bg-[var(--color-muted)] px-2 py-0.5 text-[10px] uppercase tracking-wider">
                  {inst.topology}
                </span>
              </Td>
              <Td>
                <span className="font-mono text-xs">{inst.address}</span>
              </Td>
              <Td>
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
              </Td>
              <Td>
                <span className="text-xs text-[var(--color-muted-fg)]">
                  {formatter.format(new Date(inst.created_at))}
                </span>
              </Td>
            </tr>
          ))}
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
