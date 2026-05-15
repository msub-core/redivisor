import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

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
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-[var(--color-muted-fg)]">
            {t('instances.detail.delete.confirm_input')}
          </span>
          <input
            autoFocus
            value={confirmName}
            onChange={(e) => setConfirmName(e.target.value)}
            placeholder={instance.name}
            className="w-full rounded-md border border-[var(--color-border)] bg-[var(--color-app)] px-3 py-2 font-mono text-sm text-[var(--color-app-fg)] focus:border-[var(--color-danger)] focus:outline-none"
            autoComplete="off"
          />
        </label>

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
            disabled={!canSubmit}
            className="rounded-md bg-[var(--color-danger)] px-4 py-2 text-sm font-medium text-white transition-opacity enabled:hover:opacity-90 disabled:opacity-50"
          >
            {mutation.isPending
              ? t('instances.detail.delete.submitting')
              : t('instances.detail.delete.submit')}
          </button>
        </div>
      </form>
    </Modal>
  );
}
