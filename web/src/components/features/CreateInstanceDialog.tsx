import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { api, ApiError, type CreateInstanceRequest, type Instance } from '@/lib/api';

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
      <p className="mb-4 text-sm text-[var(--color-muted-fg)]">{t('instances.create.subtitle')}</p>

      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Field
          label={t('instances.create.fields.name')}
          hint={t('instances.create.fields.name_hint')}
        >
          <Input
            required
            autoFocus
            autoComplete="off"
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
          />
        </Field>

        <Field
          label={t('instances.create.fields.addr')}
          hint={t('instances.create.fields.addr_hint')}
        >
          <Input
            required
            autoComplete="off"
            placeholder="127.0.0.1:6379"
            value={form.addr}
            onChange={(e) => setForm({ ...form, addr: e.target.value })}
          />
        </Field>

        <div className="grid grid-cols-2 gap-4">
          <Field label={t('instances.create.fields.db')}>
            <Input
              type="number"
              min={0}
              value={form.db}
              onChange={(e) => setForm({ ...form, db: e.target.value })}
            />
          </Field>
          <Field
            label={t('instances.create.fields.username')}
            hint={t('instances.create.fields.username_hint')}
          >
            <Input
              autoComplete="off"
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
            />
          </Field>
        </div>

        <Field
          label={t('instances.create.fields.password')}
          hint={t('instances.create.fields.password_hint')}
        >
          <Input
            type="password"
            autoComplete="new-password"
            value={form.password}
            onChange={(e) => setForm({ ...form, password: e.target.value })}
          />
        </Field>

        <Field
          label={t('instances.create.fields.tags')}
          hint={t('instances.create.fields.tags_hint')}
        >
          <Input
            autoComplete="off"
            placeholder="prod, cache"
            value={form.tags}
            onChange={(e) => setForm({ ...form, tags: e.target.value })}
          />
        </Field>

        {error && (
          <p className="text-sm text-[var(--color-danger)]" role="alert">
            {error}
          </p>
        )}

        <div className="mt-2 flex items-center justify-end gap-2">
          <Button type="button" variant="secondary" onClick={close} disabled={mutation.isPending}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={mutation.isPending}>
            {mutation.isPending ? t('instances.create.submitting') : t('instances.create.submit')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
