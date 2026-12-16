import type { JSX } from "react";
import { AlertCircle, Inbox, RotateCcw } from "lucide-react";

interface StatusStateProps {
  variant: "error" | "empty" | "filtered-empty";
  title: string;
  description: string;
  actionLabel?: string;
  onAction?: () => void;
}

export function StatusState({
  variant,
  title,
  description,
  actionLabel,
  onAction,
}: StatusStateProps): JSX.Element {
  const isError = variant === "error";

  return (
    <div className="flex flex-col items-center justify-center rounded-md border border-border bg-surface-elevated p-8 text-center">
      <div
        className={
          isError
            ? "mb-3 rounded-full bg-status-danger-soft p-2.5 text-status-danger"
            : "mb-3 rounded-full bg-surface-muted p-2.5 text-foreground-muted"
        }
      >
        {isError ? <AlertCircle className="h-5 w-5" /> : <Inbox className="h-5 w-5" />}
      </div>
      <h3 className="text-sm font-semibold text-foreground">{title}</h3>
      <p className="mt-1 max-w-md text-xs text-foreground-muted">{description}</p>
      {actionLabel && onAction && (
        <button
          type="button"
          onClick={onAction}
          className="mt-4 inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-3 text-xs font-medium text-foreground hover:bg-surface-hover"
        >
          <RotateCcw className="h-3.5 w-3.5" />
          <span>{actionLabel}</span>
        </button>
      )}
    </div>
  );
}
