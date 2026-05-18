import { useQuery } from '@tanstack/react-query';
import { ChevronRight, Database, Plus, RefreshCw } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { CreateInstanceDialog } from '@/components/features/CreateInstanceDialog';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Chip } from '@/components/ui/Chip';
import { DataTable } from '@/components/ui/DataTable';
import { EmptyState } from '@/components/ui/EmptyState';
import { ErrorState } from '@/components/ui/ErrorState';
import { IconButton } from '@/components/ui/IconButton';
import { PageHeader } from '@/components/ui/PageHeader';
import { Spinner } from '@/components/ui/Spinner';
import { StatGrid } from '@/components/ui/StatGrid';
import { Tag } from '@/components/ui/Tag';
import { api, type ApiError, type Instance, qk, type Topology } from '@/lib/api';
import { toast } from '@/lib/toast';

export function InstancesPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const [showCreate, setShowCreate] = useState(false);

  const { data, error, isPending, refetch, isFetching } = useQuery<Instance[], ApiError>({
    queryKey: qk.instances.list(),
    queryFn: api.instances.list,
  });

  const dateFmt = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  const counts = useMemo(() => {
    const out: Record<Topology, number> = { standalone: 0, sentinel: 0, cluster: 0 };
    for (const inst of data ?? []) out[inst.topology]++;
    return out;
  }, [data]);

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-6">
      <PageHeader
        title={t('instances.title')}
        description={t('instances.subtitle')}
        actions={
          <>
            <IconButton
              aria-label={t('instances.actions.refresh')}
              onClick={() => refetch()}
              disabled={isFetching}
            >
              <RefreshCw
                size={14}
                aria-hidden
                className={isFetching ? 'animate-spin' : undefined}
              />
            </IconButton>
            <Button onClick={() => setShowCreate(true)}>
              <Plus size={14} aria-hidden />
              {t('instances.actions.new')}
            </Button>
          </>
        }
      />

      <Card>
        <StatGrid
          items={[
            {
              label: t('instances.kpi.total'),
              value: isPending ? '—' : (data?.length ?? 0).toString(),
            },
            { label: t('instances.kpi.standalone'), value: counts.standalone.toString() },
            { label: t('instances.kpi.sentinel'), value: counts.sentinel.toString() },
            { label: t('instances.kpi.cluster'), value: counts.cluster.toString() },
          ]}
        />
      </Card>

      {isPending ? (
        <Card>
          <div className="flex items-center justify-center px-6 py-16 text-[var(--color-muted-fg)]">
            <Spinner size="md" />
          </div>
        </Card>
      ) : error ? (
        <Card>
          <ErrorState
            title={t('instances.errors.load')}
            code={error.code}
            action={
              <Button size="sm" variant="secondary" onClick={() => refetch()}>
                {t('instances.actions.refresh')}
              </Button>
            }
          />
        </Card>
      ) : data.length === 0 ? (
        <Card>
          <EmptyState
            icon={Database}
            title={t('instances.empty.title')}
            description={t('instances.empty.body')}
          />
        </Card>
      ) : (
        <Card>
          <DataTable<Instance>
            rowKey={(i) => i.id}
            rows={data}
            onRowClick={(i) => navigate(`/instances/${i.id}`)}
            columns={[
              {
                key: 'name',
                header: t('instances.columns.name'),
                cell: (i) => (
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate text-sm font-medium text-[var(--color-app-fg)]">
                      {i.name}
                    </span>
                    <span className="truncate font-mono text-[11px] text-[var(--color-fg-faint)]">
                      {i.id}
                    </span>
                  </div>
                ),
              },
              {
                key: 'topology',
                header: t('instances.columns.topology'),
                width: 'w-28',
                cell: (i) => <Chip>{i.topology}</Chip>,
              },
              {
                key: 'address',
                header: t('instances.columns.address'),
                width: 'max-w-[18ch]',
                cell: (i) => (
                  <span
                    title={i.address}
                    className="block max-w-[18ch] truncate font-mono text-xs text-[var(--color-app-fg)]"
                  >
                    {i.address}
                  </span>
                ),
              },
              {
                key: 'tags',
                header: t('instances.columns.tags'),
                cell: (i) =>
                  i.tags.length === 0 ? (
                    <span className="text-[var(--color-fg-faint)]">—</span>
                  ) : (
                    <div className="flex max-w-[24ch] flex-wrap gap-1 overflow-hidden">
                      {i.tags.slice(0, 3).map((tag) => (
                        <Tag key={tag}>{tag}</Tag>
                      ))}
                      {i.tags.length > 3 ? (
                        <span className="text-[11px] text-[var(--color-fg-faint)]">
                          +{i.tags.length - 3}
                        </span>
                      ) : null}
                    </div>
                  ),
              },
              {
                key: 'updated_at',
                header: t('instances.columns.updated_at'),
                width: 'w-36',
                cell: (i) => (
                  <span className="font-mono text-xs text-[var(--color-muted-fg)]">
                    {dateFmt.format(new Date(i.updated_at))}
                  </span>
                ),
              },
              {
                key: 'chevron',
                header: '',
                width: 'w-8',
                align: 'right',
                cell: () => (
                  <ChevronRight
                    size={14}
                    aria-hidden
                    className="text-[var(--color-fg-faint)]"
                  />
                ),
              },
            ]}
          />
        </Card>
      )}

      <CreateInstanceDialog
        open={showCreate}
        onClose={() => setShowCreate(false)}
        onCreated={(inst) => {
          setShowCreate(false);
          toast.success('instances.toast.created', { name: inst.name });
        }}
      />
    </div>
  );
}
