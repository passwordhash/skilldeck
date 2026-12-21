import type { JSX } from "react";
import { Check, RotateCcw, X } from "lucide-react";
import type { EdgeOverrideVerdict, EdgeVerdict, GraphEdge } from "@/api/types";
import { EDGE_KIND_LABELS } from "@/config/labels.config";
import { EDGE_ORIGINS, EDGE_VERDICTS } from "@/config/workbench.config";
import { formatLineRange, formatProbability } from "@/shared/lib/formatters";

interface InspectorEdgeCardProps {
  edge: GraphEdge;
  isOutgoing: boolean;
  peerName: string;
  onSelectBlock: (blockId: string) => void;
  onOverrideEdge: (edge: GraphEdge, verdict: EdgeOverrideVerdict) => void;
  isUpdating: boolean;
}

function getVerdictBadgeClass(verdict: EdgeVerdict): string {
  if (verdict === EDGE_VERDICTS.CONFIRMED) {
    return "bg-status-auto-soft text-status-auto";
  }
  if (verdict === EDGE_VERDICTS.DISMISSED) {
    return "bg-status-danger-soft text-status-danger";
  }
  return "bg-surface-muted text-foreground-muted";
}

export function InspectorEdgeCard({
  edge,
  isOutgoing,
  peerName,
  onSelectBlock,
  onOverrideEdge,
  isUpdating,
}: InspectorEdgeCardProps): JSX.Element {
  const isJev = edge.origin === EDGE_ORIGINS.JEV;
  const hasVerdict =
    edge.verdict === EDGE_VERDICTS.CONFIRMED ||
    edge.verdict === EDGE_VERDICTS.DISMISSED;

  return (
    <div className="rounded-md border border-border bg-surface p-2.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <span className="font-medium text-foreground">
          {isOutgoing ? "→" : "←"} {peerName}
        </span>
        <div className="flex items-center gap-1.5">
          <span className="rounded bg-surface-muted px-1.5 py-0.5 text-[10px] text-foreground-muted">
            {EDGE_KIND_LABELS[edge.edgeKind]}
          </span>
          {isJev && (
            <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[10px] font-medium text-accent tabular-nums">
              {formatProbability(edge.probability)}
            </span>
          )}
          {hasVerdict && (
            <span
              className={`rounded px-1.5 py-0.5 text-[10px] font-medium capitalize ${getVerdictBadgeClass(edge.verdict)}`}
            >
              {edge.verdict}
            </span>
          )}
        </div>
      </div>

      {edge.quoteText && (
        <button
          type="button"
          onClick={() => onSelectBlock(edge.blockId)}
          className="mt-1.5 block min-h-9 w-full rounded bg-surface-muted px-2 py-1 text-start font-mono text-[11px] text-foreground-muted hover:bg-surface-hover"
        >
          <span className="me-1.5 font-semibold text-foreground tabular-nums">
            [{edge.blockId || "B0"} {formatLineRange(edge.lineStart, edge.lineEnd)}]
          </span>
          <span>{edge.quoteText}</span>
        </button>
      )}

      {isJev && (
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            disabled={isUpdating}
            onClick={() => onOverrideEdge(edge, EDGE_VERDICTS.CONFIRMED)}
            className="inline-flex min-h-9 items-center gap-1 rounded border border-border bg-surface-elevated px-2.5 text-[11px] font-medium text-status-auto hover:bg-surface-hover disabled:opacity-50"
          >
            <Check className="h-3 w-3" />
            <span>Confirm</span>
          </button>
          <button
            type="button"
            disabled={isUpdating}
            onClick={() => onOverrideEdge(edge, EDGE_VERDICTS.DISMISSED)}
            className="inline-flex min-h-9 items-center gap-1 rounded border border-border bg-surface-elevated px-2.5 text-[11px] font-medium text-status-danger hover:bg-surface-hover disabled:opacity-50"
          >
            <X className="h-3 w-3" />
            <span>Dismiss</span>
          </button>
          <button
            type="button"
            disabled={isUpdating}
            onClick={() => onOverrideEdge(edge, EDGE_VERDICTS.RESET)}
            className="inline-flex min-h-9 items-center gap-1 rounded border border-border bg-surface-elevated px-2.5 text-[11px] font-medium text-foreground-muted hover:bg-surface-hover disabled:opacity-50"
          >
            <RotateCcw className="h-3 w-3" />
            <span>Reset</span>
          </button>
        </div>
      )}
    </div>
  );
}
