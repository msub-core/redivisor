import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';

interface Props {
  error?: Error | undefined;
  reset?: (() => void) | undefined;
}

export function ErrorPage({ error, reset }: Props) {
  const { t } = useTranslation();

  const goHome = () => {
    window.location.assign('/');
  };

  return (
    <div className="grid min-h-full place-items-center px-6 py-12">
      <div className="w-full max-w-md text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t('error_page.title')}</h1>
        <p className="mt-2 text-sm text-[var(--color-muted-fg)]">{t('error_page.body')}</p>
        {error?.message ? (
          <p className="mt-4 font-mono text-xs break-all text-[var(--color-danger)]">
            {error.message}
          </p>
        ) : null}
        <div className="mt-6 flex justify-center gap-2">
          {reset ? <Button onClick={reset}>{t('error_page.retry')}</Button> : null}
          <Button variant="secondary" onClick={goHome}>
            {t('error_page.go_home')}
          </Button>
        </div>
      </div>
    </div>
  );
}
