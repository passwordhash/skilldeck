import type { JSX, MouseEvent } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Background,
  Controls,
  MiniMap,
  ReactFlow,
  useNodesState,
} from "@xyflow/react";
import type { Edge, Node, NodeChange } from "@xyflow/react";
import type { CatalogSnapshot, EntityKind, GraphEdge } from "@/api/types";
import {
  ALL_FILTER_VALUE,
  DEFAULT_JEV_THRESHOLD,
  GRAPH_ENTITY_KINDS,
} from "@/config/workbench.config";
import { EntityNode } from "@/features/graph/EntityNode";
import {
  collectHighlightedEntityIds,
  filterGraphData,
  layoutGraph,
  mergeNodePositions,
} from "@/features/graph/graph.utils";
import type { EntityNodeData } from "@/features/graph/graph.utils";
import { GraphToolbar } from "@/features/graph/GraphToolbar";
import { StatusState } from "@/shared/components/StatusState";
import { useDebouncedValue } from "@/shared/hooks/useDebouncedValue";
import { collectDomainTags } from "@/shared/lib/entity.utils";

interface GraphScreenProps {
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string, activeBlockId?: string) => void;
}

const NODE_TYPES = { entityNode: EntityNode };

export function GraphScreen({
  snapshot,
  projectRoot,
  onSelectEntity,
}: GraphScreenProps): JSX.Element {
  const [search, setSearch] = useState("");
  const [visibleKinds, setVisibleKinds] = useState<ReadonlySet<EntityKind>>(
    () => new Set(GRAPH_ENTITY_KINDS),
  );
  const [jevThreshold, setJevThreshold] = useState(DEFAULT_JEV_THRESHOLD);
  const [harnessId, setHarnessId] = useState(ALL_FILTER_VALUE);
  const [domainTag, setDomainTag] = useState(ALL_FILTER_VALUE);
  const [onlyBrokenOrConflicts, setOnlyBrokenOrConflicts] = useState(false);
  const [hideBuiltin, setHideBuiltin] = useState(false);
  const [nodes, setNodes, onNodesChange] = useNodesState<Node<EntityNodeData>>([]);
  const [edges, setEdges] = useState<Edge[]>([]);
  const movedPositions = useRef(new Map<string, { x: number; y: number }>());
  const [layoutError, setLayoutError] = useState<string | null>(null);
  const [layoutNonce, setLayoutNonce] = useState(0);

  const debouncedSearch = useDebouncedValue(search);
  const debouncedThreshold = useDebouncedValue(jevThreshold);
  const domainTags = useMemo(
    () => collectDomainTags(snapshot.entities),
    [snapshot.entities],
  );

  const filtered = useMemo(
    () =>
      filterGraphData(
        snapshot.entities,
        snapshot.edges,
        snapshot.doctorSummary.issues,
        {
          visibleKinds,
          jevThreshold: debouncedThreshold,
          harnessId,
          domainTag,
          onlyBrokenOrConflicts,
          hideBuiltin,
        },
        projectRoot,
      ),
    [
      snapshot.entities,
      snapshot.edges,
      snapshot.doctorSummary.issues,
      visibleKinds,
      debouncedThreshold,
      harnessId,
      domainTag,
      onlyBrokenOrConflicts,
      hideBuiltin,
      projectRoot,
    ],
  );

  const highlightedIds = useMemo(
    () => collectHighlightedEntityIds(snapshot.entities, debouncedSearch),
    [snapshot.entities, debouncedSearch],
  );

  const highlightedNodes = useMemo(
    () =>
      nodes.map((node) => ({
        ...node,
        data: { ...node.data, highlighted: highlightedIds.has(node.id) },
      })),
    [nodes, highlightedIds],
  );

  useEffect(() => {
    let cancelled = false;
    setLayoutError(null);
    layoutGraph(filtered.entities, filtered.edges, snapshot.harnesses, projectRoot)
      .then((result) => {
        if (cancelled) {
          return;
        }
        setNodes(mergeNodePositions(result.nodes, movedPositions.current));
        setEdges(result.edges);
      })
      .catch((error: unknown) => {
        if (cancelled) {
          return;
        }
        setLayoutError(error instanceof Error ? error.message : "Unexpected layout failure");
      });
    return () => {
      cancelled = true;
    };
  }, [filtered, snapshot.harnesses, projectRoot, setNodes, layoutNonce]);

  const handleNodesChange = useCallback(
    (changes: NodeChange<Node<EntityNodeData>>[]): void => {
      for (const change of changes) {
        if (change.type === "position" && change.position) {
          movedPositions.current.set(change.id, change.position);
        }
      }
      onNodesChange(changes);
    },
    [onNodesChange],
  );

  const handleRetryLayout = useCallback((): void => {
    setLayoutNonce((nonce) => nonce + 1);
  }, []);

  const handleResetLayout = useCallback((): void => {
    movedPositions.current.clear();
    setLayoutNonce((nonce) => nonce + 1);
  }, []);

  const handleToggleKind = useCallback((kind: EntityKind): void => {
    setVisibleKinds((previous) => {
      const next = new Set(previous);
      if (next.has(kind)) {
        next.delete(kind);
      } else {
        next.add(kind);
      }
      return next;
    });
  }, []);

  const handleResetFilters = useCallback((): void => {
    setSearch("");
    setVisibleKinds(new Set(GRAPH_ENTITY_KINDS));
    setJevThreshold(DEFAULT_JEV_THRESHOLD);
    setHarnessId(ALL_FILTER_VALUE);
    setDomainTag(ALL_FILTER_VALUE);
    setOnlyBrokenOrConflicts(false);
    setHideBuiltin(false);
  }, []);

  const handleToggleBroken = useCallback((): void => {
    setOnlyBrokenOrConflicts((previous) => !previous);
  }, []);

  const handleToggleHideBuiltin = useCallback((): void => {
    setHideBuiltin((previous) => !previous);
  }, []);

  const handleNodeClick = useCallback(
    (_event: MouseEvent, node: Node): void => {
      onSelectEntity(node.id);
    },
    [onSelectEntity],
  );

  const handleEdgeClick = useCallback(
    (_event: MouseEvent, edge: Edge): void => {
      const raw = (edge.data as { edge?: GraphEdge } | undefined)?.edge;
      if (raw) {
        onSelectEntity(raw.fromEntityId, raw.blockId || undefined);
      }
    },
    [onSelectEntity],
  );

  const isEmpty = snapshot.entities.length === 0;
  const isFilteredEmpty = !isEmpty && filtered.entities.length === 0;

  return (
    <div className="flex h-full flex-col">
      <GraphToolbar
        search={search}
        onSearchChange={setSearch}
        visibleKinds={visibleKinds}
        onToggleKind={handleToggleKind}
        jevThreshold={jevThreshold}
        onJevThresholdChange={setJevThreshold}
        harnessId={harnessId}
        onHarnessChange={setHarnessId}
        harnesses={snapshot.harnesses}
        domainTag={domainTag}
        onDomainTagChange={setDomainTag}
        domainTags={domainTags}
        onlyBrokenOrConflicts={onlyBrokenOrConflicts}
        onToggleBrokenOrConflicts={handleToggleBroken}
        hideBuiltin={hideBuiltin}
        onToggleHideBuiltin={handleToggleHideBuiltin}
        onResetLayout={handleResetLayout}
      />

      <div className="relative flex-1">
        {isEmpty && (
          <div className="p-6">
            <StatusState
              variant="empty"
              title="No entities discovered"
              description="Run Rescan to discover skills, prompts, and agents across your harnesses."
            />
          </div>
        )}
        {isFilteredEmpty && (
          <div className="p-6">
            <StatusState
              variant="filtered-empty"
              title="No matching graph nodes"
              description="Adjust your entity types, harness, domain, or broken-only filters to see entities."
              actionLabel="Reset Filters"
              onAction={handleResetFilters}
            />
          </div>
        )}
        {!isEmpty && !isFilteredEmpty && layoutError !== null && (
          <div className="p-6">
            <StatusState
              variant="error"
              title="Graph layout failed"
              description={layoutError}
              actionLabel="Retry"
              onAction={handleRetryLayout}
            />
          </div>
        )}
        {!isEmpty && !isFilteredEmpty && layoutError === null && (
          <ReactFlow
            nodes={highlightedNodes}
            edges={edges}
            nodeTypes={NODE_TYPES}
            onNodesChange={handleNodesChange}
            onNodeClick={handleNodeClick}
            onEdgeClick={handleEdgeClick}
            fitView
            proOptions={{ hideAttribution: true }}
          >
            <Background gap={18} size={1} />
            <Controls />
            <MiniMap
              pannable
              zoomable
              nodeColor="var(--surface-hover)"
              nodeStrokeColor="var(--border-strong)"
              maskColor="var(--surface-overlay)"
            />
          </ReactFlow>
        )}
      </div>
    </div>
  );
}
