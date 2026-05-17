import { useQuery } from '@tanstack/react-query';
import { Eye, Search } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { Modal } from '@/components/ui/Modal';
import { api, ApiError, type KeyDetail, type KeyList, type RedisKeyType, qk } from '@/lib/api';

// KeyBrowser is the read-only key explorer mounted on InstanceDetailPage.
// It pages through SCAN cursors so the dashboard never asks Redis for
// "all the keys" — for a 10M-key instance that's the difference between
// instant feedback and a 30s server stall.
export function KeyBrowser({ instanceID }: { instanceID: string }) {
  const { t } = useTranslation();

  // Pending text in the input vs the value we actually send to the API.
  // Splitting them lets the user type freely without spamming SCAN on
  // every keystroke; submission ("Apply" button or Enter) commits.
  const [pendingMatch, setPendingMatch] = useState('');
  const [match, setMatch] = useState('');
  const [count, setCount] = useState(50);

  // SCAN is stateful: each page returns the cursor for the next one,
  // and "0" means the walk is done. We push cursors onto a stack so
  // the back button can pop without re-walking from zero.
  const [cursorStack, setCursorStack] = useState<number[]>([0]);
  const cursor = cursorStack[cursorStack.length - 1] ?? 0;

  const [selectedKey, setSelectedKey] = useState<string | null>(null);

  const list = useQuery<KeyList, ApiError>({
    queryKey: qk.keys.list(instanceID, { cursor, match, count }),
    queryFn: () => api.keys.list(instanceID, { cursor, match, count }),
    enabled: instanceID.length > 0,
  });

  const applyMatch = () => {
    setMatch(pendingMatch.trim());
    setCursorStack([0]);
  };

  const goNext = () => {
    if (!list.data) return;
    if (list.data.cursor === 0) return;
    setCursorStack((s) => [...s, list.data!.cursor]);
  };

  const goBack = () => {
    setCursorStack((s) => (s.length > 1 ? s.slice(0, -1) : s));
  };

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">{t('keys.title')}</h2>
          <p className="mt-1 text-sm text-[var(--color-muted-fg)]">{t('keys.subtitle')}</p>
        </div>
      </div>

      <form
        className="mt-4 flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          applyMatch();
        }}
      >
        <label className="flex min-w-0 flex-1 flex-col gap-1 text-xs text-[var(--color-muted-fg)]">
          <span>{t('keys.filters.match.label')}</span>
          <div className="relative">
            <Search
              size={14}
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-[var(--color-muted-fg)]"
            />
            <input
              type="text"
              value={pendingMatch}
              onChange={(e) => setPendingMatch(e.target.value)}
              placeholder={t('keys.filters.match.placeholder')}
              className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] py-1.5 pr-3 pl-8 font-mono text-sm focus:border-[var(--color-accent)] focus:outline-none"
            />
          </div>
        </label>
        <label className="flex flex-col gap-1 text-xs text-[var(--color-muted-fg)]">
          <span>{t('keys.filters.count.label')}</span>
          <input
            type="number"
            value={count}
            min={1}
            max={500}
            onChange={(e) => setCount(Number(e.target.value))}
            className="w-24 rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] px-3 py-1.5 text-sm focus:border-[var(--color-accent)] focus:outline-none"
          />
        </label>
        <button
          type="submit"
          className="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity hover:opacity-90"
        >
          {t('keys.filters.apply')}
        </button>
      </form>

      <div className="mt-5">
        {list.isPending ? (
          <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
        ) : list.isError ? (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {list.error.code === 'scan_failed'
              ? t('keys.errors.scan_failed')
              : list.error.code === 'connect_failed'
                ? t('keys.errors.connect_failed')
                : (list.error.message ?? t('keys.errors.generic'))}
          </p>
        ) : list.data.keys.length === 0 ? (
          <p className="text-sm text-[var(--color-muted-fg)]">{t('keys.empty')}</p>
        ) : (
          <table className="w-full table-fixed border-collapse text-sm">
            <thead>
              <tr className="border-b border-[var(--color-border)] text-left text-[10px] tracking-wider text-[var(--color-muted-fg)] uppercase">
                <th className="py-2">{t('keys.table.key')}</th>
                <th className="w-24 py-2">{t('keys.table.type')}</th>
                <th className="w-32 py-2">{t('keys.table.ttl')}</th>
                <th className="w-16 py-2" />
              </tr>
            </thead>
            <tbody>
              {list.data.keys.map((entry) => (
                <tr
                  key={entry.key}
                  className="border-b border-[var(--color-border)]/60 last:border-b-0"
                >
                  <td className="truncate py-2 pr-2 font-mono text-xs">{entry.key}</td>
                  <td className="py-2">
                    <TypeChip kind={entry.type} />
                  </td>
                  <td className="py-2 text-xs text-[var(--color-muted-fg)]">
                    {formatTTL(entry.ttl_seconds, t)}
                  </td>
                  <td className="py-2 text-right">
                    <button
                      type="button"
                      onClick={() => setSelectedKey(entry.key)}
                      aria-label={t('keys.actions.inspect')}
                      className="inline-flex items-center justify-center rounded-md p-1.5 text-[var(--color-muted-fg)] hover:bg-[var(--color-muted)] hover:text-[var(--color-app-fg)]"
                    >
                      <Eye size={14} aria-hidden="true" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="mt-4 flex items-center justify-between gap-3 text-xs text-[var(--color-muted-fg)]">
        <span>
          {t('keys.pagination.cursor', { cursor })}
          {list.data?.cursor === 0 ? ` · ${t('keys.pagination.end')}` : ''}
        </span>
        <div className="flex gap-2">
          <button
            type="button"
            onClick={goBack}
            disabled={cursorStack.length <= 1}
            className="rounded-md border border-[var(--color-border)] px-3 py-1 transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            {t('keys.pagination.back')}
          </button>
          <button
            type="button"
            onClick={goNext}
            disabled={!list.data || list.data.cursor === 0}
            className="rounded-md border border-[var(--color-border)] px-3 py-1 transition-opacity enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            {t('keys.pagination.next')}
          </button>
        </div>
      </div>

      <KeyDetailDialog
        instanceID={instanceID}
        keyName={selectedKey}
        onClose={() => setSelectedKey(null)}
      />
    </section>
  );
}

function KeyDetailDialog({
  instanceID,
  keyName,
  onClose,
}: {
  instanceID: string;
  keyName: string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const detail = useQuery<KeyDetail, ApiError>({
    queryKey: qk.keys.detail(instanceID, keyName ?? ''),
    queryFn: () => api.keys.lookup(instanceID, keyName!),
    enabled: keyName !== null,
  });

  return (
    <Modal
      open={keyName !== null}
      onClose={onClose}
      title={keyName ? t('keys.detail.title', { key: keyName }) : ''}
    >
      {detail.isPending ? (
        <p className="text-sm text-[var(--color-muted-fg)]">{t('common.loading')}</p>
      ) : detail.isError ? (
        <p className="text-sm text-[var(--color-danger)]" role="alert">
          {detail.error.code === 'key_not_found'
            ? t('keys.detail.errors.not_found')
            : detail.error.code === 'connect_failed'
              ? t('keys.errors.connect_failed')
              : (detail.error.message ?? t('keys.errors.generic'))}
        </p>
      ) : (
        <KeyDetailBody detail={detail.data} />
      )}
    </Modal>
  );
}

function KeyDetailBody({ detail }: { detail: KeyDetail }) {
  const { t } = useTranslation();
  return (
    <div className="flex max-h-[60vh] flex-col gap-3 overflow-hidden">
      <dl className="grid grid-cols-[6rem_1fr] gap-y-2 text-sm">
        <dt className="text-[var(--color-muted-fg)]">{t('keys.table.type')}</dt>
        <dd>
          <TypeChip kind={detail.type} />
        </dd>
        <dt className="text-[var(--color-muted-fg)]">{t('keys.table.ttl')}</dt>
        <dd className="text-xs">{formatTTL(detail.ttl_seconds, t)}</dd>
        <dt className="text-[var(--color-muted-fg)]">{t('keys.detail.length')}</dt>
        <dd className="font-mono text-xs">
          {detail.length.toLocaleString()}
          {detail.truncated ? ` · ${t('keys.detail.truncated')}` : ''}
        </dd>
      </dl>

      <div className="min-h-0 flex-1 overflow-auto rounded-md border border-[var(--color-border)] bg-[var(--color-app-bg)] p-3 font-mono text-xs">
        {renderElements(detail)}
      </div>
    </div>
  );
}

function renderElements(detail: KeyDetail) {
  if (detail.elements.length === 0) {
    return <span className="text-[var(--color-muted-fg)]">—</span>;
  }
  if (detail.type === 'string') {
    // Strings are shown as a single block so long values wrap nicely.
    return <pre className="whitespace-pre-wrap break-all">{detail.elements[0]?.value}</pre>;
  }
  if (detail.type === 'hash' || detail.type === 'stream') {
    return (
      <table className="w-full border-collapse">
        <tbody>
          {detail.elements.map((el, i) => (
            <tr key={`${el.field}-${i}`} className="border-b border-[var(--color-border)]/40">
              <td className="py-1 pr-3 align-top text-[var(--color-muted-fg)]">{el.field}</td>
              <td className="py-1 break-all">{el.value}</td>
            </tr>
          ))}
        </tbody>
      </table>
    );
  }
  if (detail.type === 'zset') {
    return (
      <table className="w-full border-collapse">
        <tbody>
          {detail.elements.map((el, i) => (
            <tr key={`${el.value}-${i}`} className="border-b border-[var(--color-border)]/40">
              <td className="py-1 break-all">{el.value}</td>
              <td className="py-1 pl-3 text-right text-[var(--color-muted-fg)]">{el.score}</td>
            </tr>
          ))}
        </tbody>
      </table>
    );
  }
  // list / set
  return (
    <ul className="space-y-1">
      {detail.elements.map((el, i) => (
        <li key={`${el.value}-${i}`} className="break-all">
          {el.value}
        </li>
      ))}
    </ul>
  );
}

const TYPE_COLORS: Record<RedisKeyType, string> = {
  string: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
  list: 'bg-amber-500/15 text-amber-700 dark:text-amber-300',
  hash: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300',
  set: 'bg-fuchsia-500/15 text-fuchsia-700 dark:text-fuchsia-300',
  zset: 'bg-violet-500/15 text-violet-700 dark:text-violet-300',
  stream: 'bg-rose-500/15 text-rose-700 dark:text-rose-300',
  none: 'bg-[var(--color-muted)] text-[var(--color-muted-fg)]',
};

function TypeChip({ kind }: { kind: RedisKeyType }) {
  return (
    <span
      className={`inline-block rounded-full px-2 py-0.5 text-[10px] tracking-wider uppercase ${TYPE_COLORS[kind]}`}
    >
      {kind}
    </span>
  );
}

// formatTTL handles the -1 / -2 sentinels the backend forwards from
// Redis: -1 = no expiry, -2 = key vanished between SCAN and TTL fan-out.
function formatTTL(seconds: number, t: (k: string) => string) {
  if (seconds === -1) return t('keys.ttl.none');
  if (seconds === -2) return t('keys.ttl.gone');
  if (seconds < 60) return `${seconds}s`;
  const m = Math.floor(seconds / 60);
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h`;
  const d = Math.floor(h / 24);
  return `${d}d`;
}
