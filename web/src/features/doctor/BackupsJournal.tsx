import type { JSX } from "react";
import { useState } from "react";
import { Check, RotateCcw, X } from "lucide-react";
import type { BackupRecord } from "@/api/types";
import { StatusState } from "@/shared/components/StatusState";
import { WorkbenchSkeleton } from "@/shared/components/WorkbenchSkeleton";
import { formatTimestamp } from "@/shared/lib/formatters";

interface BackupsJournalProps {
  backups: BackupRecord[] | undefined;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
  onRestore: (backupId: string) => void;
  isRestoring: boolean;
  lastPreRestoreBackup: BackupRecord | null;
}

export function BackupsJournal({
  backups,
  isLoading,
  isError,
  onRetry,
  onRestore,
  isRestoring,
  lastPreRestoreBackup,
}: BackupsJournalProps): JSX.Element {
  const [pendingId, setPendingId] = useState<string | null>(null);

  const handleRestore = (backupId: string): void => {
    setPendingId(null);
    onRestore(backupId);
  };

  return (
    <section className="space-y-2">
      <h3 className="text-xs font-semibold text-foreground">Backups Journal</h3>
      {lastPreRestoreBackup && (
        <p
          role="status"
          className="rounded-md border border-status-auto bg-status-auto-soft px-2.5 py-2 text-xs text-foreground"
        >
          Restored. Previous state saved as pre-restore backup{" "}
          <span className="font-mono text-status-auto">{lastPreRestoreBackup.id}</span>
        </p>
      )}
      {isLoading && <WorkbenchSkeleton rows={3} />}
      {isError && (
        <StatusState
          variant="error"
          title="Unable to load backups"
          description="Check that the backend is reachable and retry."
          actionLabel="Retry"
          onAction={onRetry}
        />
      )}
      {!isLoading && !isError && (!backups || backups.length === 0) && (
        <div className="rounded-md border border-border bg-surface-elevated p-4 text-xs text-foreground-muted">
          No backups recorded yet. Safe fixes create automatic backups here.
        </div>
      )}
      {backups && backups.length > 0 && (
        <div className="divide-y divide-border rounded-md border border-border bg-surface-elevated">
          {backups.map((record) => {
            const isPending = record.id === pendingId;
            return (
              <div
                key={record.id}
                className="flex flex-wrap items-center justify-between gap-2 p-3"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="font-medium text-foreground">
                      {record.summary || record.issueKind}
                    </span>
                    <span className="rounded bg-surface-muted px-1.5 py-0.5 text-[10px] text-foreground-muted">
                      {record.issueKind}
                    </span>
                    <span className="text-[11px] text-foreground-muted tabular-nums">
                      {formatTimestamp(record.createdAt)}
                    </span>
                  </div>
                  <p className="mt-0.5 truncate font-mono text-[11px] text-foreground-muted">
                    {record.originalPath}
                  </p>
                  {isPending && (
                    <p role="alert" className="mt-1 text-xs text-status-warning">
                      Restore? Replaces{" "}
                      <span className="font-mono">{record.originalPath}</span>
                    </p>
                  )}
                </div>
                {isPending ? (
                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      disabled={isRestoring}
                      onClick={() => handleRestore(record.id)}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-status-warning bg-status-warning-soft px-2.5 text-xs font-medium text-status-warning hover:opacity-90 disabled:opacity-50"
                    >
                      <Check className="h-3.5 w-3.5" />
                      <span>Confirm restore</span>
                    </button>
                    <button
                      type="button"
                      disabled={isRestoring}
                      onClick={() => setPendingId(null)}
                      aria-label="Cancel restore"
                      className="inline-flex min-h-9 min-w-9 items-center justify-center rounded-md border border-border bg-surface px-2.5 text-xs text-foreground hover:bg-surface-hover disabled:opacity-50"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    disabled={isRestoring || Boolean(record.restoredAt)}
                    onClick={() => setPendingId(record.id)}
                    className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    <span>{record.restoredAt ? "Restored" : "Restore"}</span>
                  </button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
