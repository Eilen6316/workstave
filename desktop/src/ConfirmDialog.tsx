import { useEffect, useState } from 'react';

interface ConfirmDialogProps {
  title: string;
  description: string;
  confirmLabel: string;
  cancelLabel: string;
  secondaryActionLabel?: string;
  onSecondaryAction?: () => Promise<void>;
  onConfirm: () => Promise<void>;
  onClose: () => void;
}

export function ConfirmDialog({
  title,
  description,
  confirmLabel,
  cancelLabel,
  secondaryActionLabel,
  onSecondaryAction,
  onConfirm,
  onClose,
}: ConfirmDialogProps) {
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [busy, onClose]);

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
    >
      <div className="modal-sheet" style={{ maxWidth: 420 }}>
        <div className="modal-head">
          <h2>{title}</h2>
          <button
            type="button"
            className="btn-icon"
            aria-label={cancelLabel}
            disabled={busy}
            onClick={onClose}
          >
            ✕
          </button>
        </div>
        <div className="modal-body">
          <p className="meta-text" style={{ margin: 0, fontSize: 13.5, lineHeight: 1.65 }}>
            {description}
          </p>
        </div>
        <div className="modal-foot">
          <button type="button" className="btn" disabled={busy} onClick={onClose}>
            {cancelLabel}
          </button>
          {secondaryActionLabel && onSecondaryAction && (
            <button
              type="button"
              className="btn"
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                try {
                  await onSecondaryAction();
                  onClose();
                } finally {
                  setBusy(false);
                }
              }}
            >
              {secondaryActionLabel}
            </button>
          )}
          <button
            type="button"
            className="btn btn-danger-solid"
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              try {
                await onConfirm();
                onClose();
              } finally {
                setBusy(false);
              }
            }}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
