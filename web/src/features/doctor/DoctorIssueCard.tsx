import type { JSX } from "react";
import type { DoctorIssue, FixAction, IssueSeverity } from "@/api/types";
import { FIX_ACTION_LABELS } from "@/config/labels.config";
import { DoctorIssueDiff } from "@/features/doctor/DoctorIssueDiff";

interface DoctorIssueCardProps {
  issue: DoctorIssue;
  onApplyFix: (issueId: string, action: FixAction) => void;
  isFixing: boolean;
}

function getSeverityBadge(severity: IssueSeverity): string {
  switch (severity) {
    case "error":
      return "bg-status-danger-soft text-status-danger";
    case "warning":
      return "bg-status-warning-soft text-status-warning";
    case "info":
      return "bg-status-manual-soft text-status-manual";
  }
}

export function DoctorIssueCard({
  issue,
  onApplyFix,
  isFixing,
}: DoctorIssueCardProps): JSX.Element {
  return (
    <article className="rounded-md border border-border bg-surface-elevated p-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span
              className={`rounded px-1.5 py-0.5 text-[10px] font-semibold ${getSeverityBadge(issue.severity)}`}
            >
              {issue.severity}
            </span>
            <h4 className="text-xs font-semibold text-foreground">{issue.title}</h4>
            {issue.harnessId && (
              <span className="rounded bg-surface-muted px-1.5 py-0.5 text-[10px] text-foreground-muted">
                {issue.harnessId}
              </span>
            )}
          </div>
          <p className="mt-1 text-xs text-foreground-muted">{issue.detail}</p>
          {issue.targetPath && (
            <p className="mt-1 truncate font-mono text-[11px] text-foreground-muted">
              {issue.targetPath}
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {issue.suggestedActions.map((action) => (
            <button
              key={action}
              type="button"
              disabled={isFixing}
              onClick={() => onApplyFix(issue.id, action)}
              className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
            >
              {FIX_ACTION_LABELS[action]}
            </button>
          ))}
        </div>
      </div>

      {issue.unifiedDiff && <DoctorIssueDiff unifiedDiff={issue.unifiedDiff} />}
    </article>
  );
}
