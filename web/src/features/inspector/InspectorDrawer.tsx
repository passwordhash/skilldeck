import type { JSX } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  useEntityContentQuery,
  useOverrideEdgeMutation,
  useSetPolicyMutation,
} from "@/api/queries";
import type {
  CatalogSnapshot,
  EdgeVerdict,
  GraphEdge,
  HarnessDescriptor,
  VisibilityMode,
} from "@/api/types";
import { InspectorEdges } from "@/features/inspector/InspectorEdges";
import { InspectorHeader } from "@/features/inspector/InspectorHeader";
import { InspectorPolicies } from "@/features/inspector/InspectorPolicies";
import { InspectorSource } from "@/features/inspector/InspectorSource";
import { resolvePolicyScope } from "@/shared/lib/entity.utils";

interface InspectorDrawerProps {
  snapshot: CatalogSnapshot;
  entityId: string | null;
  initialBlockId: string | null;
  projectRoot: string;
  onClose: () => void;
  onError: (message: string) => void;
}

export function InspectorDrawer({
  snapshot,
  entityId,
  initialBlockId,
  projectRoot,
  onClose,
  onError,
}: InspectorDrawerProps): JSX.Element | null {
  const [selectedBlockId, setSelectedBlockId] = useState<string | null>(
    initialBlockId,
  );

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent): void => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [onClose]);

  const entity = useMemo(
    () => snapshot.entities.find((item) => item.id === entityId) ?? null,
    [snapshot.entities, entityId],
  );

  const entityNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const item of snapshot.entities) {
      map.set(item.id, item.canonicalName);
    }
    return map;
  }, [snapshot.entities]);

  const contentQuery = useEntityContentQuery(entity?.id ?? null);
  const setPolicyMutation = useSetPolicyMutation();
  const overrideEdgeMutation = useOverrideEdgeMutation();

  const handleModeChange = useCallback(
    (harness: HarnessDescriptor, mode: VisibilityMode): void => {
      if (!entity) {
        return;
      }
      setPolicyMutation.mutate(
        {
          entityId: entity.id,
          harnessId: harness.id,
          scope: resolvePolicyScope(harness, projectRoot),
          projectRoot,
          mode,
        },
        { onError: (error) => onError(error.message) },
      );
    },
    [entity, projectRoot, setPolicyMutation, onError],
  );

  const handleOverrideEdge = useCallback(
    (edge: GraphEdge, verdict: EdgeVerdict): void => {
      overrideEdgeMutation.mutate(
        {
          fromEntityId: edge.fromEntityId,
          targetSlug: edge.targetSlug,
          edgeKind: edge.edgeKind,
          verdict,
        },
        { onError: (error) => onError(error.message) },
      );
    },
    [overrideEdgeMutation, onError],
  );

  const handleSelectBlock = useCallback((blockId: string): void => {
    setSelectedBlockId(blockId || null);
  }, []);

  if (!entity) {
    return null;
  }

  return (
    <div className="fixed inset-0 z-40">
      <button
        type="button"
        aria-label="Close inspector backdrop"
        onClick={onClose}
        className="fixed inset-0 bg-surface-overlay"
      />
      <aside
        aria-label="Entity inspector"
        className="fixed inset-y-0 end-0 z-10 flex w-full max-w-lg flex-col border-s border-border bg-surface-elevated"
      >
        <InspectorHeader entity={entity} onClose={onClose} />
        <div className="flex-1 overflow-y-auto">
          <InspectorPolicies
            entity={entity}
            harnesses={snapshot.harnesses}
            projectRoot={projectRoot}
            onModeChange={handleModeChange}
            isUpdating={setPolicyMutation.isPending}
          />
          <InspectorEdges
            entityId={entity.id}
            edges={snapshot.edges}
            entityNameById={entityNameById}
            onSelectBlock={handleSelectBlock}
            onOverrideEdge={handleOverrideEdge}
            isUpdating={overrideEdgeMutation.isPending}
          />
          <InspectorSource
            content={contentQuery.data}
            isLoading={contentQuery.isLoading}
            isError={contentQuery.isError}
            onRetry={() => void contentQuery.refetch()}
            activeBlockId={selectedBlockId ?? initialBlockId}
          />
        </div>
      </aside>
    </div>
  );
}
