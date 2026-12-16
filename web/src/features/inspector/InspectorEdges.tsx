import type { JSX } from "react";
import { Check, X } from "lucide-react";
import type { EdgeVerdict, GraphEdge } from "../../api/types";
import { EDGE_KIND_LABELS } from "../../config/labels.config";
import { EDGE_ORIGINS, EDGE_VERDICTS } from "../../config/workbench.config";
import {
  formatLineRange,
  formatProbability,
} from "../../shared/lib/formatters";

interface InspectorEdgesProps {
  entityId: string;
  edges: GraphEdge[];
  entityNameById: Map<string, string>;
  onSelectBlock: (blockId: string) => void;
  onOverrideEdge: (edge: GraphEdge, verdict: EdgeVerdict) => void;
  isUpdating: boolean;
}

export function InspectorEdges({
  entityId,
  edges,
  entityNameById,
  onSelectBlock,
  onOverrideEdge,
  isUpdating,
}: InspectorEdgesProps): JSX.Element {
  const related = edges.filter(
    (e) => e.fromEntityId === entityId || e.toEntityId === entityId,
  );

  return (
    <section className="space-y-2 border-b border-border p-4">
      <h3 className="text-xs font-semibold text-foreground">
        Dependencies & Relations ({related.length})
      </h3>
      {related.length === 0 && (
        <p className="text-xs text-foreground-muted">
          No incoming or outgoing edges detected.
        </p>
      )}
      <div className="space-y-2">
        {related.map((edge) => {
          const isOutgoing = edge.fromEntityId === entityId;
          const peerId = isOutgoing ? edge.toEntityId : edge.fromEntityId;
          const peerName = entityNameById.get(peerId) ?? edge.targetSlug;
          const isJev = edge.origin === EDGE_ORIGINS.JEV;

          return (
            <div
              key={edge.id}
              className="rounded-md border border-border bg-surface p-2.5 text-xs"
            >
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
                </div>
              </div>

              {edge.quoteText && (
                <button
                  type="button"
                  onClick={() => onSelectBlock(edge.blockId)}
                  className="mt-1.5 block w-full rounded bg-surface-muted px-2 py-1 text-start font-mono text-[11px] text-foreground-muted hover:bg-surface-hover"
                >
                  <span className="me-1.5 font-semibold text-foreground tabular-nums">
                    [{edge.blockId || "B0"} {formatLineRange(edge.lineStart, edge.lineEnd)}]
                  </span>
                  <span>{edge.quoteText}</span>
                </button>
              )}

              {isJev && (
                <div className="mt-2 flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={isUpdating}
                    onClick={() => onOverrideEdge(edge, EDGE_VERDICTS.CONFIRMED)}
                    className="inline-flex min-h-8 items-center gap-1 rounded border border-border bg-surface-elevated px-2 text-[11px] font-medium text-status-auto hover:bg-surface-hover disabled:opacity-50"
                  >
                    <Check className="h-3 w-3" />
                    <span>Confirm</span>
                  </button>
                  <button
                    type="button"
                    disabled={isUpdating}
                    onClick={() => onOverrideEdge(edge, EDGE_VERDICTS.DISMISSED)}
                    className="inline-flex min-h-8 items-center gap-1 rounded border border-border bg-surface-elevated px-2 text-[11px] font-medium text-status-danger hover:bg-surface-hover disabled:opacity-50"
                  >
                    <X className="h-3 w-3" />
                    <span>Dismiss</span>
                  </button>
                </div>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
