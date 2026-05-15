import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { api, qk } from '@/lib/api';
import { applyApiErrors } from '@/lib/forms/applyApiErrors';
import { fieldError } from '@/lib/forms/fieldError';
import { useZodForm } from '@/lib/forms/useZodForm';

import { deleteInstanceSchema } from './DeleteInstanceDialog.schema';

interface Props {
  open: boolean;
  onClose: () => void;
  onDeleted: () => void;
  instance: { id: string; name: string };
}

// DeleteInstanceDialog requires the user to retype the instance name
// before the destructive button activates. The pattern stops a stray
// click on a dashboard row from wiping an instance — borrowed from
// GitHub's repo-deletion modal.
export function DeleteInstanceDialog({ open, onClose, onDeleted, instance }: Props) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const schema = useMemo(() => deleteInstanceSchema(instance.name), [instance.name]);
  const form = useZodForm(schema, {
    mode: 'onChange',
    defaultValues: { confirmName: '' },
  });

  const mutation = useMutation({
    mutationFn: () => api.instances.remove(instance.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: qk.instances.all() });
      onDeleted();
      form.reset();
    },
    onError: (err) => applyApiErrors(form, err),
  });

  const submit = form.handleSubmit(() => mutation.mutate());

  const close = () => {
    if (mutation.isPending) return;
    form.reset();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.detail.delete.confirm_title')}>
      <p className="text-sm text-[var(--color-muted-fg)]">
        {t('instances.detail.delete.confirm_body')}
      </p>

      <form onSubmit={submit} className="mt-4 flex flex-col gap-3">
        <Field
          label={t('instances.detail.delete.confirm_input')}
          error={fieldError(form.formState.errors.confirmName, t)}
        >
          <Input
            autoFocus
            autoComplete="off"
            variant="danger"
            className="font-mono"
            placeholder={instance.name}
            {...form.register('confirmName')}
          />
        </Field>

        <div className="mt-2 flex items-center justify-end gap-2">
          <Button type="button" variant="secondary" onClick={close} disabled={mutation.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            variant="danger"
            disabled={!form.formState.isValid}
            loading={mutation.isPending}
          >
            {mutation.isPending
              ? t('instances.detail.delete.submitting')
              : t('instances.detail.delete.submit')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
