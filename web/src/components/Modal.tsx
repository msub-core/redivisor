import { useEffect, useRef, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

// Modal is a small accessibility-aware dialog primitive.
//
// We use the native <dialog> element so focus trapping, escape-to-close,
// and the inert backdrop come for free from the browser. The portal
// makes sure the dialog sits at the document root, away from any
// transformed/positioned ancestors that would clip it.
export function Modal({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement | null>(null);

  useEffect(() => {
    const dlg = ref.current;
    if (!dlg) return;
    if (open && !dlg.open) {
      dlg.showModal();
    } else if (!open && dlg.open) {
      dlg.close();
    }
  }, [open]);

  if (!open) return null;

  return createPortal(
    <dialog
      ref={ref}
      onCancel={(e) => {
        // The browser fires `cancel` on Escape. Translate to our prop.
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        // Click outside the inner panel closes — <dialog> bubbles
        // backdrop clicks to itself, not its children.
        if (e.target === ref.current) {
          onClose();
        }
      }}
      className="m-auto bg-transparent p-0 backdrop:bg-black/50 backdrop:backdrop-blur-sm"
    >
      <div className="w-[min(36rem,calc(100vw-2rem))] rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6 shadow-xl">
        <div className="mb-4 flex items-start justify-between gap-4">
          <h2 className="text-lg font-semibold tracking-tight text-[var(--color-app-fg)]">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded-md p-1 text-[var(--color-muted-fg)] hover:bg-[var(--color-muted)]"
          >
            ✕
          </button>
        </div>
        {children}
      </div>
    </dialog>,
    document.body,
  );
}
