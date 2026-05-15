import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useMutation, useQueryClient } from '@tanstack/react-query';

import { api, ApiError, type CreateInstanceRequest, type Instance } from '@/lib/api';
import { Modal } from '@/components/Modal';

interface Props {
  open: boolean;
  onClose: () => void;
  onCreated: (inst: Instance) => void;
}

interface FormState {
  name: string;
  addr: string;
  db: string;
  username: string;
  password: string;
  tags: string;
}

const initial: FormState = {
  name: '',
  addr: '',
  db: '0',
  username: '',
  password: '',
  tags: '',
};

export function CreateInstanceDialog({ open, onClose, onCreated }: Props) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [form, setForm] = useState<FormState>(initial);
  const [error, setError] = useState<string | null>(null);

  const reset = () => {
    setForm(initial);
    setError(null);
  };

  const mutation = useMutation({
    mutationFn: (payload: CreateInstanceRequest) => api.instances.create(payload),
    onSuccess: (inst) => {
      void queryClient.invalidateQueries({ queryKey: ['instances'] });
      onCreated(inst);
      reset();
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const dbNum = form.db.trim() === '' ? 0 : Number(form.db);
    if (!Number.isInteger(dbNum) || dbNum < 0) {
      setError(t('instances.create.errors.validation_failed'));
      return;
    }

    const tags = form.tags
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean);

    const payload: CreateInstanceRequest = {
      name: form.name.trim(),
      addr: form.addr.trim(),
      db: dbNum,
      ...(form.username.trim() ? { username: form.username.trim() } : {}),
      ...(form.password ? { password: form.password } : {}),
      ...(tags.length > 0 ? { tags } : {}),
    };

    mutation.mutate(payload, {
      onError: (err) => {
        if (err instanceof ApiError) {
          if (err.code === 'already_exists') {
            setError(t('instances.create.errors.already_exists'));
          } else if (err.code === 'validation_failed') {
            const detail = err.details ? Object.values(err.details).join(' / ') : '';
            setError(
              detail
                ? `${t('instances.create.errors.validation_failed')} (${detail})`
                : t('instances.create.errors.validation_failed'),
            );
          } else {
            setError(err.message || t('instances.create.errors.generic'));
          }
        } else {
          setError(t('instances.create.errors.generic'));
        }
      },
    });
  };

  const close = () => {
    if (mutation.isPending) return; // don't drop in-flight submissions
    reset();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.create.title')}>
      <p className="mb-4 text-sm text-[var(--color-muted-fg)]">
        {t('instances.create.subtitle')}
      </p>

      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Field
          label={t('instances.create.fields.name')}
          hint={t('instances.create.fields.name_hint')}
        >
          <input
            required
            autoFocus
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
            className={inputClass}
            autoComplete="off"
          />
        </Field>

        <Field
          label={t('instances.create.fields.addr')}
          hint={t('instances.create.fields.addr_hint')}
        >
          <input
            required
            value={form.addr}
            onChange={(e) => setForm({ ...form, addr: e.target.value })}
            className={inputClass}
            autoComplete="off"
            placeholder="127.0.0.1:6379"
          />
        </Field>

        <div className="grid grid-cols-2 gap-4">
          <Field label={t('instances.create.fields.db')}>
            <input
              type="number"
              min={0}
              value={form.db}
              onChange={(e) => setForm({ ...form, db: e.target.value })}
              className={inputClass}
            />
          </Field>
          <Field
            label={t('instances.create.fields.username')}
            hint={t('instances.create.fields.username_hint')}
          >
            <input
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
              className={inputClass}
              autoComplete="off"
            />
          </Field>
        </div>

        <Field
          label={t('instances.create.fields.password')}
          hint={t('instances.create.fields.password_hint')}
        >
          <input
            type="password"
            value={form.password}
            onChange={(e) => setForm({ ...form, password: e.target.value })}
            className={inputClass}
            autoComplete="new-password"
          />
        </Field>

        <Field
          label={t('instances.create.fields.tags')}
          hint={t('instances.create.fields.tags_hint')}
        >
          <input
            value={form.tags}
            onChange={(e) => setForm({ ...form, tags: e.target.value })}
            className={inputClass}
            autoComplete="off"
            placeholder="prod, cache"
          />
        </Field>

        {error && (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {error}
          </p>
        )}

        <div className="mt-2 flex items-center justify-end gap-2">
          <button
            type="button"
            onClick={close}
            disabled={mutation.isPending}
            className="rounded-md border border-[var(--color-border)] bg-transparent px-4 py-2 text-sm text-[var(--color-app-fg)] enabled:hover:bg-[var(--color-muted)] disabled:opacity-50"
          >
            {t('common.cancel')}
          </button>
          <button
            type="submit"
            disabled={mutation.isPending}
            className="rounded-md bg-[var(--color-accent)] px-4 py-2 text-sm font-medium text-[var(--color-accent-fg)] transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            {mutation.isPending
              ? t('instances.create.submitting')
              : t('instances.create.submit')}
          </button>
        </div>
      </form>
    </Modal>
  );
}

const inputClass =
  'w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 text-sm text-[var(--color-app-fg)] focus:border-[var(--color-accent)] focus:outline-none';

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      <span className="text-[var(--color-muted-fg)]">{label}</span>
      {children}
      {hint && <span className="text-xs text-[var(--color-muted-fg)]">{hint}</span>}
    </label>
  );
}
