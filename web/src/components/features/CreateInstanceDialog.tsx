import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Callout } from '@/components/ui/Callout';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { PasswordInput } from '@/components/ui/PasswordInput';
import {
  api,
  ApiError,
  type CreateInstanceRequest,
  type Instance,
  type PingResult,
  qk,
} from '@/lib/api';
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

  const create = useMutation({
    mutationFn: api.instances.create,
    onSuccess: (inst) => {
      void queryClient.invalidateQueries({ queryKey: qk.instances.all() });
      onCreated(inst);
      form.reset();
      preflight.reset();
    },
    onError: (err) => applyApiErrors(form, err),
  });

  const preflight = useMutation<PingResult, ApiError, CreateInstanceValues>({
    mutationFn: (v) =>
      api.instances.preflight({
        addr: v.addr.trim(),
        db: v.db.trim() ? Number(v.db.trim()) : 0,
        username: v.username.trim() || undefined,
        password: v.password || undefined,
      }),
  });

  // Editing any auth- or address-affecting field invalidates the
  // previous preflight result so the operator never reads a stale
  // "Connection OK" while the form has since changed.
  const watched = form.watch(['addr', 'db', 'username', 'password']);
  useEffect(() => {
    if (preflight.isIdle) return;
    preflight.reset();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, watched);

  const submit = form.handleSubmit((values) => create.mutate(toPayload(values)));

  const onTest = () => {
    const values = form.getValues();
    if (!values.addr.trim()) {
      form.setError('addr', { message: 'instances.create.preflight.errors.addr_required' });
      return;
    }
    preflight.mutate(values);
  };

  const close = () => {
    if (create.isPending) return;
    form.reset();
    preflight.reset();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.create.title')}>
      <p className="mb-5 text-sm text-[var(--color-muted-fg)]">
        {t('instances.create.subtitle')}
      </p>

      <form onSubmit={submit} className="flex flex-col gap-5" noValidate>
        <FormSection title={t('instances.create.sections.connection')}>
          <Field
            label={t('instances.create.fields.name')}
            hint={t('instances.create.fields.name_hint')}
            error={fieldError(form.formState.errors.name, t)}
          >
            <Input autoFocus autoComplete="off" {...form.register('name')} />
          </Field>

          <div className="grid grid-cols-[1fr_6rem] gap-3">
            <Field
              label={t('instances.create.fields.addr')}
              hint={t('instances.create.fields.addr_hint')}
              error={fieldError(form.formState.errors.addr, t)}
            >
              <Input
                autoComplete="off"
                placeholder="127.0.0.1:6379"
                mono
                {...form.register('addr')}
              />
            </Field>
            <Field
              label={t('instances.create.fields.db')}
              error={fieldError(form.formState.errors.db, t)}
            >
              <Input type="number" min={0} mono {...form.register('db')} />
            </Field>
          </div>
        </FormSection>

        <FormSection title={t('instances.create.sections.auth')}>
          <div className="grid grid-cols-2 gap-3">
            <Field
              label={t('instances.create.fields.username')}
              hint={t('instances.create.fields.username_hint')}
            >
              <Input autoComplete="off" {...form.register('username')} />
            </Field>
            <Field
              label={t('instances.create.fields.password')}
              hint={t('instances.create.fields.password_hint')}
            >
              <PasswordInput autoComplete="new-password" {...form.register('password')} />
            </Field>
          </div>
        </FormSection>

        <FormSection title={t('instances.create.sections.metadata')}>
          <Field
            label={t('instances.create.fields.tags')}
            hint={t('instances.create.fields.tags_hint')}
          >
            <Input autoComplete="off" placeholder="prod, cache" {...form.register('tags')} />
          </Field>
        </FormSection>

        <PreflightResult state={preflight} />

        <div className="mt-2 flex items-center justify-between gap-2 border-t border-[var(--color-border)] pt-4">
          <Button
            type="button"
            variant="secondary"
            onClick={onTest}
            loading={preflight.isPending}
            disabled={create.isPending}
          >
            {preflight.isPending
              ? t('instances.create.preflight.running')
              : t('instances.create.preflight.action')}
          </Button>

          <div className="flex items-center gap-2">
            <Button type="button" variant="ghost" onClick={close} disabled={create.isPending}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" loading={create.isPending}>
              {create.isPending
                ? t('instances.create.submitting')
                : t('instances.create.submit')}
            </Button>
          </div>
        </div>
      </form>
    </Modal>
  );
}

function FormSection({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3">
      <h3 className="text-[11px] font-medium tracking-wider text-[var(--color-fg-faint)] uppercase">
        {title}
      </h3>
      {children}
    </section>
  );
}

function PreflightResult({
  state,
}: {
  state: {
    data: PingResult | undefined;
    error: ApiError | null;
    isIdle: boolean;
    isSuccess: boolean;
    isError: boolean;
  };
}) {
  const { t } = useTranslation();
  if (state.isIdle) return null;

  if (state.isError && state.error) {
    const err = state.error;
    let msg = t('instances.create.preflight.errors.generic');
    switch (err.code) {
      case 'connect_failed':
        msg = t('instances.create.preflight.errors.connect_failed');
        break;
      case 'deadline_exceeded':
        msg = t('instances.create.preflight.errors.deadline_exceeded');
        break;
      case 'auth_required':
        msg = t('instances.create.preflight.errors.auth_required');
        break;
      case 'auth_failed':
        msg = t('instances.create.preflight.errors.auth_failed');
        break;
      case 'ping_failed':
        msg = t('instances.create.preflight.errors.ping_failed');
        break;
      case 'info_failed':
        msg = t('instances.create.preflight.errors.info_failed');
        break;
      default:
        if (err.message) msg = err.message;
    }
    return <Callout tone="danger">{msg}</Callout>;
  }

  if (state.isSuccess && state.data) {
    const info = state.data.info;
    const rows: Array<[string, string | undefined]> = [
      [t('instances.create.preflight.fields.redis_version'), info.redis_version],
      [t('instances.create.preflight.fields.redis_mode'), info.redis_mode],
      [t('instances.create.preflight.fields.role'), info.role],
    ];
    return (
      <Callout tone="success" title={t('instances.create.preflight.ok')} hideIcon={false}>
        <dl className="mt-1 grid grid-cols-[8rem_1fr] gap-y-1 text-xs">
          {rows
            .filter(([, v]) => Boolean(v))
            .map(([label, value]) => (
              <div key={label} className="contents">
                <dt className="text-[var(--color-muted-fg)]">{label}</dt>
                <dd className="font-mono text-[var(--color-app-fg)]">{value}</dd>
              </div>
            ))}
        </dl>
      </Callout>
    );
  }

  return null;
}

