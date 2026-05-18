import { useTranslation } from 'react-i18next';

// ComingSoonPage is a friendly placeholder for routes whose backing
// screens haven't landed yet (instances, backups). Clicking the menu
// item shouldn't feel like a dead end — we explain what will live here.
export function ComingSoonPage({ titleKey }: { titleKey: string }) {
  const { t } = useTranslation();
  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-4">
      <h1 className="text-3xl font-semibold tracking-tight">{t(titleKey)}</h1>
      <div className="rounded-xl border border-dashed border-[var(--color-border)] bg-[var(--color-surface)] p-8 text-center">
        <p className="text-sm text-[var(--color-muted-fg)]">
          이 화면은 곧 추가됩니다 / Coming soon / 即将上线
        </p>
      </div>
    </div>
  );
}
