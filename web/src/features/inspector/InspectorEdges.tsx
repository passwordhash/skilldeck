import type { JSX } from "react";
import { useMemo } from "react";
import type { EdgeOverrideVerdict, GraphEdge } from "@/api/types";
import { InspectorEdgeCard } from "@/features/inspector/InspectorEdgeCard";

interface InspectorEdgesProps {
  entityId: string;
  edges: GraphEdge[];
  entityNameById: Map<string, string>;
  onSelectBlock: (blockId: string) => void;
  onOverrideEdge: (edge: GraphEdge, verdict: EdgeOverrideVerdict) => void;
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
  const related = useMemo(
    () =>
      edges.filter(
        (edge) => edge.fromEntityId === entityId || edge.toEntityId === entityId,
      ),
    [edges, entityId],
  );

  return (
    <section className="space-y-2 border-b border-border p-4">
      <h3 className="text-xs font-semibold text-foreground tabular-nums">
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
          return (
            <InspectorEdgeCard
              key={edge.id}
              edge={edge}
              isOutgoing={isOutgoing}
              peerName={peerName}
              onSelectBlock={onSelectBlock}
              onOverrideEdge={onOverrideEdge}
              isUpdating={isUpdating}
            />
          );
        })}
      </div>
    </section>
  );
}
