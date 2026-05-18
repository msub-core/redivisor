import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { api, type Instance, qk, type UpdateInstanceRequest } from '@/lib/api';
import { applyApiErrors } from '@/lib/forms/applyApiErrors';
import { fieldError } from '@/lib/forms/fieldError';
import { useZodForm } from '@/lib/forms/useZodForm';

import { editInstanceSchema, type EditInstanceValues } from './EditInstanceDialog.schema';

interface Props {
  open: boolean;
  onClose: () => void;
  onUpdated: (inst: Instance) => void;
  instance: Instance;
}

function tagsToString(tags: string[]): string {
  return tags.join(', ');
}

function parseTags(raw: string): string[] {
  return raw
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean);
}

function tagsEqual(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}

// buildPatch returns only the fields the user actually changed. Sending
// the full record on every save would clobber the stored password with
// a blank string — the empty-password-keeps-secret rule lives here.
function buildPatch(values: EditInstanceValues, original: Instance): UpdateInstanceRequest {
  const patch: UpdateInstanceRequest = {};

  const name = values.name.trim();
  if (name !== original.name) patch.name = name;

  const addr = values.addr.trim();
  if (addr !== original.address) patch.addr = addr;

  const dbTrim = values.db.trim();
  const db = dbTrim === '' ? 0 : Number(dbTrim);
  if (db !== (original.db ?? 0)) patch.db = db;

  const tags = parseTags(values.tags);
  if (!tagsEqual(tags, original.tags)) patch.tags = tags;

  // Credentials are only sent when the user typed a new password. The
  // username field tags along so an operator can switch ACL users in
  // the same save, but a blank password preserves the existing secret.
  if (values.password !== '') {
    patch.credentials = {
      username: values.username.trim(),
      password: values.password,
    };
  }

  return patch;
}

export function EditInstanceDialog({ open, onClose, onUpdated, instance }: Props) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();

  const defaultValues = useMemo<EditInstanceValues>(
    () => ({
      name: instance.name,
      addr: instance.address,
      db: String(instance.db ?? 0),
      username: '',
      password: '',
      tags: tagsToString(instance.tags),
    }),
    [instance],
  );

  const form = useZodForm(editInstanceSchema, { defaultValues });

  // Re-seed the form whenever the dialog opens against a freshly
  // fetched instance — otherwise stale defaults stick around after a
  // refetch.
  useEffect(() => {
    if (open) form.reset(defaultValues);
  }, [open, defaultValues, form]);

  const mutation = useMutation({
    mutationFn: (patch: UpdateInstanceRequest) => api.instances.update(instance.id, patch),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: qk.instances.all() });
      onUpdated(updated);
    },
    onError: (err) => applyApiErrors(form, err),
  });

  const submit = form.handleSubmit((values) => {
    const patch = buildPatch(values, instance);
    if (Object.keys(patch).length === 0) {
      onClose();
      return;
    }
    mutation.mutate(patch);
  });

  const close = () => {
    if (mutation.isPending) return;
    form.reset(defaultValues);
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.edit.title')}>
      <p className="mb-4 text-sm text-[var(--color-muted-fg)]">{t('instances.edit.subtitle')}</p>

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
            hint={t('instances.edit.fields.username_hint')}
          >
            <Input autoComplete="off" {...form.register('username')} />
          </Field>
        </div>

        <Field
          label={t('instances.create.fields.password')}
          hint={t('instances.edit.fields.password_hint')}
        >
          <Input
            type="password"
            autoComplete="new-password"
            placeholder={t('instances.edit.fields.password_placeholder')}
            {...form.register('password')}
          />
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
            {mutation.isPending ? t('instances.edit.submitting') : t('instances.edit.submit')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
