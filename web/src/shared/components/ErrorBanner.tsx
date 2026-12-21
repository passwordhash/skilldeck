import type { JSX } from "react";
import { AlertCircle, X } from "lucide-react";

interface ErrorBannerProps {
  message: string;
  onDismiss: () => void;
}

export function ErrorBanner({
  message,
  onDismiss,
}: ErrorBannerProps): JSX.Element {
  return (
    <div
      role="alert"
      className="flex items-start justify-between gap-2 border-b border-status-danger bg-status-danger-soft px-3 py-1.5 text-xs text-status-danger"
    >
      <div className="flex min-w-0 items-center gap-2">
        <AlertCircle className="h-4 w-4 shrink-0" />
        <span className="min-w-0 break-words">{message}</span>
      </div>
      <button
        type="button"
        onClick={onDismiss}
        aria-label="Dismiss error"
        className="inline-flex min-h-9 min-w-9 shrink-0 items-center justify-center rounded hover:bg-surface-hover"
      >
        <X className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}
