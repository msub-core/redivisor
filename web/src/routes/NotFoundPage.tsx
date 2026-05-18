import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';

import { Button } from '@/components/ui/Button';

export function NotFoundPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();

  return (
    <div className="grid min-h-full place-items-center px-6 py-12">
      <div className="w-full max-w-md text-center">
        <p className="font-mono text-sm text-[var(--color-muted-fg)]">{t('not_found.code')}</p>
        <h1 className="mt-2 text-3xl font-semibold tracking-tight">{t('not_found.title')}</h1>
        <p className="mt-2 text-sm text-[var(--color-muted-fg)]">{t('not_found.body')}</p>
        <Button onClick={() => navigate('/')} className="mt-6">
          {t('not_found.go_home')}
        </Button>
      </div>
    </div>
  );
}
