import type { JSX, MouseEvent } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Background, Controls, MiniMap, ReactFlow } from "@xyflow/react";
import type { Edge, Node } from "@xyflow/react";
import type { CatalogSnapshot, GraphEdge } from "@/api/types";
import {
  ALL_FILTER_VALUE,
  DEFAULT_JEV_THRESHOLD,
} from "@/config/workbench.config";
import { EntityNode } from "@/features/graph/EntityNode";
import { filterGraphData, layoutGraph } from "@/features/graph/graph.utils";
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
  const [jevThreshold, setJevThreshold] = useState(DEFAULT_JEV_THRESHOLD);
  const [harnessId, setHarnessId] = useState(ALL_FILTER_VALUE);
  const [domainTag, setDomainTag] = useState(ALL_FILTER_VALUE);
  const [onlyBrokenOrConflicts, setOnlyBrokenOrConflicts] = useState(false);
  const [hideBuiltin, setHideBuiltin] = useState(false);
  const [layout, setLayout] = useState<{
    nodes: Node<EntityNodeData>[];
    edges: Edge[];
  }>({ nodes: [], edges: [] });

  const debouncedSearch = useDebouncedValue(search);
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
          jevThreshold,
          harnessId,
          domainTag,
          onlyBrokenOrConflicts,
          hideBuiltin,
          search: debouncedSearch,
        },
        projectRoot,
      ),
    [
      snapshot.entities,
      snapshot.edges,
      snapshot.doctorSummary.issues,
      jevThreshold,
      harnessId,
      domainTag,
      onlyBrokenOrConflicts,
      hideBuiltin,
      debouncedSearch,
      projectRoot,
    ],
  );

  useEffect(() => {
    let cancelled = false;
    void layoutGraph(
      filtered.entities,
      filtered.edges,
      snapshot.harnesses,
      projectRoot,
      debouncedSearch,
    ).then((result) => {
      if (!cancelled) {
        setLayout(result);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [filtered, snapshot.harnesses, projectRoot, debouncedSearch]);

  const handleResetFilters = useCallback((): void => {
    setSearch("");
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
              description="Adjust your harness, domain, or broken-only filters to see entities."
              actionLabel="Reset Filters"
              onAction={handleResetFilters}
            />
          </div>
        )}
        {!isEmpty && !isFilteredEmpty && (
          <ReactFlow
            nodes={layout.nodes}
            edges={layout.edges}
            nodeTypes={NODE_TYPES}
            onNodeClick={handleNodeClick}
            onEdgeClick={handleEdgeClick}
            fitView
            proOptions={{ hideAttribution: true }}
          >
            <Background gap={18} size={1} />
            <Controls />
            <MiniMap pannable zoomable />
          </ReactFlow>
        )}
      </div>
    </div>
  );
}
