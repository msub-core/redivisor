import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { api, type CreateInstanceRequest, type Instance, qk } from '@/lib/api';
import { applyApiErrors } from '@/lib/forms/applyApiErrors';
import { fieldError } from '@/lib/forms/fieldError';
import { useZodForm } from '@/lib/forms/useZodForm';

import { createInstanceSchema, type CreateInstanceValues } from './CreateInstanceDialog.schema';

interface Props {
  open: boolean;
  onClose: () => void;
  onCreated: (inst: Instance) => void;
}

const defaultValues: CreateInstanceValues = {
  name: '',
  addr: '',
  db: '0',
  username: '',
  password: '',
  tags: '',
};

function toPayload(v: CreateInstanceValues): CreateInstanceRequest {
  const dbTrim = v.db.trim();
  const tags = v.tags
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean);
  return {
    name: v.name.trim(),
    addr: v.addr.trim(),
    db: dbTrim === '' ? 0 : Number(dbTrim),
    ...(v.username.trim() ? { username: v.username.trim() } : {}),
    ...(v.password ? { password: v.password } : {}),
    ...(tags.length > 0 ? { tags } : {}),
  };
}

export function CreateInstanceDialog({ open, onClose, onCreated }: Props) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const form = useZodForm(createInstanceSchema, { defaultValues });

  const mutation = useMutation({
    mutationFn: api.instances.create,
    onSuccess: (inst) => {
      void queryClient.invalidateQueries({ queryKey: qk.instances.all() });
      onCreated(inst);
      form.reset();
    },
    onError: (err) => applyApiErrors(form, err),
  });

  const submit = form.handleSubmit((values) => mutation.mutate(toPayload(values)));

  const close = () => {
    if (mutation.isPending) return;
    form.reset();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.create.title')}>
      <p className="mb-4 text-sm text-[var(--color-muted-fg)]">{t('instances.create.subtitle')}</p>

      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field
          label={t('instances.create.fields.name')}
          hint={t('instances.create.fields.name_hint')}
          error={fieldError(form.formState.errors.name, t)}
        >
          <Input autoFocus autoComplete="off" {...form.register('name')} />
        </Field>

        <Field
          label={t('instances.create.fields.addr')}
          hint={t('instances.create.fields.addr_hint')}
          error={fieldError(form.formState.errors.addr, t)}
        >
          <Input autoComplete="off" placeholder="127.0.0.1:6379" {...form.register('addr')} />
        </Field>

        <div className="grid grid-cols-2 gap-4">
          <Field
            label={t('instances.create.fields.db')}
            error={fieldError(form.formState.errors.db, t)}
          >
            <Input type="number" min={0} {...form.register('db')} />
          </Field>
          <Field
            label={t('instances.create.fields.username')}
            hint={t('instances.create.fields.username_hint')}
          >
            <Input autoComplete="off" {...form.register('username')} />
          </Field>
        </div>

        <Field
          label={t('instances.create.fields.password')}
          hint={t('instances.create.fields.password_hint')}
        >
          <Input type="password" autoComplete="new-password" {...form.register('password')} />
        </Field>

        <Field
          label={t('instances.create.fields.tags')}
          hint={t('instances.create.fields.tags_hint')}
        >
          <Input autoComplete="off" placeholder="prod, cache" {...form.register('tags')} />
        </Field>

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
