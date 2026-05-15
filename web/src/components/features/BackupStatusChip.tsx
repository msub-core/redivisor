import { useTranslation } from 'react-i18next';

import type { BackupStatus } from '@/lib/api';

const STYLE: Record<BackupStatus, string> = {
  queued: 'border-[var(--color-border)] text-[var(--color-muted-fg)]',
  running: 'border-[var(--color-accent)]/40 text-[var(--color-accent)]',
  succeeded:
    'border-[var(--color-success)]/40 text-[var(--color-success)] bg-[var(--color-success)]/10',
  failed: 'border-[var(--color-danger)]/40 text-[var(--color-danger)] bg-[var(--color-danger)]/10',
  canceled:
    'border-[var(--color-warning)]/40 text-[var(--color-warning)] bg-[var(--color-warning)]/10',
};

export function BackupStatusChip({ status }: { status: BackupStatus }) {
  const { t } = useTranslation();
  return (
    <span
      className={[
        'inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] font-medium tracking-wider uppercase',
        STYLE[status],
      ].join(' ')}
    >
      {t(`backups.status.${status}`)}
    </span>
  );
}
