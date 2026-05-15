import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';

import { api, ApiError, type VersionInfo } from '@/lib/api';

export function HomePage() {
  const { t } = useTranslation();
  const { data, error, isLoading } = useQuery<VersionInfo, ApiError>({
    queryKey: ['version'],
    queryFn: api.version,
  });

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">
          {t('home.title')}
        </h1>
        <p className="mt-1 text-sm text-[var(--color-muted-fg)]">
          {t('home.subtitle')}
        </p>
      </header>

      <section
        aria-busy={isLoading}
        className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6 shadow-sm"
      >
        {isLoading && (
          <p className="text-sm text-[var(--color-muted-fg)]">
            {t('home.version.loading')}
          </p>
        )}
        {error && (
          <p className="text-sm text-[var(--color-danger)]">
            {t('home.version.error')}{' '}
            <span className="font-mono text-xs">[{error.code}]</span>
          </p>
        )}
        {data && <VersionTable info={data} />}
      </section>

      <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <h2 className="text-sm font-semibold uppercase tracking-wider text-[var(--color-muted-fg)]">
          {t('home.next.title')}
        </h2>
        <p className="mt-2 text-sm">{t('home.next.body')}</p>
      </section>
    </div>
  );
}

function VersionTable({ info }: { info: VersionInfo }) {
  const { t } = useTranslation();
  const rows: Array<[string, string]> = [
    [t('home.fields.version'), info.version],
    [t('home.fields.commit'), info.commit],
    [t('home.fields.build_date'), info.build_date],
    [t('home.fields.go_version'), info.go_version],
    [t('home.fields.platform'), `${info.os}/${info.arch}`],
  ];
  return (
    <dl className="grid grid-cols-[10rem_1fr] gap-y-3 text-sm">
      {rows.map(([label, value]) => (
        <div key={label} className="contents">
          <dt className="text-[var(--color-muted-fg)]">{label}</dt>
          <dd className="font-mono text-xs sm:text-sm">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
