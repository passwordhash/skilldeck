import type { JSX } from "react";
import { useMemo } from "react";
import type { EntityContentDetail } from "../../api/types";
import { StatusState } from "../../shared/components/StatusState";
import { InspectorSourceSkeleton } from "./InspectorSourceSkeleton";

interface InspectorSourceProps {
  content: EntityContentDetail | undefined;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
  activeBlockId: string | null;
}

export function InspectorSource({
  content,
  isLoading,
  isError,
  onRetry,
  activeBlockId,
}: InspectorSourceProps): JSX.Element {
  const activeRange = useMemo(() => {
    if (!content || !activeBlockId) {
      return null;
    }
    const block = content.blocks.find((b) => b.id === activeBlockId);
    if (!block) {
      return null;
    }
    return { start: block.lineStart, end: block.lineEnd };
  }, [content, activeBlockId]);

  if (isLoading) {
    return <InspectorSourceSkeleton />;
  }

  if (isError || !content) {
    return (
      <div className="p-4">
        <StatusState
          variant="error"
          title="Unable to load source file"
          description="Check that the backend server is reachable and retry."
          actionLabel="Retry"
          onAction={onRetry}
        />
      </div>
    );
  }

  const lines = content.rawContent.split("\n");

  return (
    <section className="space-y-3 p-4">
      <h3 className="text-xs font-semibold text-foreground">Source File</h3>
      <div className="max-h-80 overflow-auto rounded-md border border-border bg-surface font-mono text-[11px]">
        {lines.map((line, idx) => {
          const lineNo = idx + 1;
          const isHighlighted =
            activeRange !== null &&
            lineNo >= activeRange.start &&
            lineNo <= activeRange.end;

          return (
            <div
              key={lineNo}
              className={`flex px-2 py-0.5 ${isHighlighted ? "bg-accent-soft" : ""}`}
            >
              <span className="me-3 w-8 shrink-0 select-none text-end text-foreground-muted tabular-nums">
                {lineNo}
              </span>
              <span className="whitespace-pre-wrap break-all text-foreground">
                {line || " "}
              </span>
            </div>
          );
        })}
      </div>

      {content.driftDiff && (
        <div className="space-y-1">
          <h4 className="text-xs font-semibold text-status-warning">
            Split-Brain Drift Diff
          </h4>
          <pre className="max-h-48 overflow-auto rounded-md border border-border bg-surface p-2 font-mono text-[11px] text-foreground">
            {content.driftDiff}
          </pre>
        </div>
      )}

      {content.worktreeDeltas.length > 0 && (
        <div className="space-y-2">
          <h4 className="text-xs font-semibold text-foreground">
            Worktree Deltas ({content.worktreeDeltas.length})
          </h4>
          {content.worktreeDeltas.map((delta) => (
            <div
              key={`${delta.worktreePath}-${delta.relativePath}`}
              className="rounded-md border border-border bg-surface p-2"
            >
              <div className="text-[11px] font-medium text-foreground">
                {delta.worktreeName} ({delta.status})
              </div>
              {delta.unifiedDiff && (
                <pre className="mt-1 max-h-40 overflow-auto font-mono text-[11px] text-foreground-muted">
                  {delta.unifiedDiff}
                </pre>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
