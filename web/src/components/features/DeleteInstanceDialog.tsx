import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/components/ui/Button';
import { Field } from '@/components/ui/Field';
import { Input } from '@/components/ui/Input';
import { Modal } from '@/components/ui/Modal';
import { api, ApiError } from '@/lib/api';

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
  const [confirmName, setConfirmName] = useState('');
  const [error, setError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: () => api.instances.remove(instance.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['instances'] });
      onDeleted();
      setConfirmName('');
      setError(null);
    },
  });

  const canSubmit = confirmName.trim() === instance.name && !mutation.isPending;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    setError(null);
    mutation.mutate(undefined, {
      onError: (err) => {
        if (err instanceof ApiError) {
          setError(err.message || t('instances.detail.errors.delete_failed'));
        } else {
          setError(t('instances.detail.errors.delete_failed'));
        }
      },
    });
  };

  const close = () => {
    if (mutation.isPending) return;
    setConfirmName('');
    setError(null);
    onClose();
  };

  return (
    <Modal open={open} onClose={close} title={t('instances.detail.delete.confirm_title')}>
      <p className="text-sm text-[var(--color-muted-fg)]">
        {t('instances.detail.delete.confirm_body')}
      </p>

      <form onSubmit={handleSubmit} className="mt-4 flex flex-col gap-3">
        <Field label={t('instances.detail.delete.confirm_input')}>
          <Input
            autoFocus
            autoComplete="off"
            variant="danger"
            className="font-mono"
            placeholder={instance.name}
            value={confirmName}
            onChange={(e) => setConfirmName(e.target.value)}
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
          <Button type="submit" variant="danger" disabled={!canSubmit} loading={mutation.isPending}>
            {mutation.isPending
              ? t('instances.detail.delete.submitting')
              : t('instances.detail.delete.submit')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
