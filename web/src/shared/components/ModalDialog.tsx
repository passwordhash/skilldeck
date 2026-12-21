import { useEffect, useRef } from "react";
import type { JSX, ReactNode } from "react";
import { X } from "lucide-react";

interface ModalDialogProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  isBusy?: boolean;
}

const FOCUSABLE_SELECTOR =
  "input:not([type=\"hidden\"]):not([disabled]), select:not([disabled]), textarea:not([disabled]), button[type=\"submit\"]";

export function ModalDialog({
  open,
  title,
  onClose,
  children,
  isBusy = false,
}: ModalDialogProps): JSX.Element | null {
  const panelRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  const busyRef = useRef(isBusy);
  busyRef.current = isBusy;
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) {
      return undefined;
    }
    const previouslyFocused =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;

    const panel = panelRef.current;
    const firstField = panel?.querySelector<HTMLElement>(FOCUSABLE_SELECTOR);
    if (firstField) {
      firstField.focus();
    } else {
      panel?.focus();
    }

    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === "Escape" && !busyRef.current) {
        onCloseRef.current();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      previouslyFocused?.focus();
    };
  }, [open]);

  if (!open) {
    return null;
  }

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-50 flex items-center justify-center p-4"
    >
      <button
        type="button"
        aria-label="Close dialog backdrop"
        disabled={isBusy}
        onClick={onClose}
        className="fixed inset-0 bg-surface-overlay disabled:cursor-default"
      />
      <div
        ref={panelRef}
        tabIndex={-1}
        className="relative z-10 w-full max-w-md rounded-lg border border-border bg-surface-elevated outline-none"
      >
        <div className="flex items-center justify-between border-b border-border px-4 py-3">
          <h2 className="text-sm font-semibold text-foreground">{title}</h2>
          <button
            type="button"
            disabled={isBusy}
            onClick={onClose}
            aria-label="Close dialog"
            className="inline-flex min-h-9 min-w-9 items-center justify-center rounded text-foreground-muted hover:bg-surface-hover hover:text-foreground disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="p-4">{children}</div>
      </div>
    </div>
  );
}
