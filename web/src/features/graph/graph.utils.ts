import ELK from "elkjs/lib/elk.bundled.js";
import type { Edge, Node } from "@xyflow/react";
import type {
  Entity,
  GraphEdge,
  HarnessDescriptor,
  VisibilityMode,
} from "../../api/types";
import {
  ALL_FILTER_VALUE,
  EDGE_KINDS,
  EDGE_ORIGINS,
  EDGE_VERDICTS,
  VISIBILITY_MODES,
} from "../../config/workbench.config";
import { formatProbability } from "../../shared/lib/formatters";
import { resolveEffectiveMode } from "../../shared/lib/entity.utils";

export interface EntityNodeData extends Record<string, unknown> {
  entity: Entity;
  harnesses: HarnessDescriptor[];
  projectRoot: string;
  highlighted: boolean;
}

export interface GraphFilters {
  jevThreshold: number;
  harnessId: string;
  domainTag: string;
  onlyBrokenOrConflicts: boolean;
  hideBuiltin: boolean;
  search: string;
}

const elk = new ELK();
const NODE_WIDTH = 240;
const NODE_HEIGHT = 86;

export function filterGraphData(
  entities: Entity[],
  edges: GraphEdge[],
  filters: GraphFilters,
  projectRoot: string,
): { entities: Entity[]; edges: GraphEdge[] } {
  const visibleEdges = edges.filter((edge) => {
    if (edge.verdict === EDGE_VERDICTS.DISMISSED) {
      return false;
    }
    if (edge.origin === EDGE_ORIGINS.JEV && edge.probability < filters.jevThreshold) {
      return false;
    }
    if (filters.onlyBrokenOrConflicts) {
      const isConflict = edge.edgeKind === EDGE_KINDS.CONFLICTS_WITH;
      const isBroken = edge.brokenInHarnesses.length > 0;
      if (!isConflict && !isBroken) {
        return false;
      }
    }
    return true;
  });

  const edgeEntityIds = new Set<string>();
  for (const edge of visibleEdges) {
    edgeEntityIds.add(edge.fromEntityId);
    if (edge.toEntityId) {
      edgeEntityIds.add(edge.toEntityId);
    }
  }

  const visibleEntities = entities.filter((entity) => {
    if (filters.hideBuiltin && entity.isBuiltin) {
      return false;
    }
    if (filters.domainTag !== ALL_FILTER_VALUE && entity.domainTag !== filters.domainTag) {
      return false;
    }
    if (filters.harnessId !== ALL_FILTER_VALUE) {
      const mode: VisibilityMode = resolveEffectiveMode(
        entity,
        filters.harnessId,
        projectRoot,
      );
      if (mode === VISIBILITY_MODES.OFF) {
        return false;
      }
    }
    if (filters.onlyBrokenOrConflicts) {
      const matchesFlag = entity.hasBrokenDeps || entity.hasDrift;
      if (!matchesFlag && !edgeEntityIds.has(entity.id)) {
        return false;
      }
    }
    return true;
  });

  const entityIdSet = new Set(visibleEntities.map((e) => e.id));
  const finalEdges = visibleEdges.filter(
    (edge) => entityIdSet.has(edge.fromEntityId) && entityIdSet.has(edge.toEntityId),
  );

  return { entities: visibleEntities, edges: finalEdges };
}

function resolveEdgeStroke(edge: GraphEdge): string {
  if (edge.brokenInHarnesses.length > 0) {
    return "var(--status-danger)";
  }
  if (edge.edgeKind === EDGE_KINDS.CONFLICTS_WITH) {
    return "var(--status-warning)";
  }
  return "var(--border-strong)";
}

export async function layoutGraph(
  entities: Entity[],
  edges: GraphEdge[],
  harnesses: HarnessDescriptor[],
  projectRoot: string,
  searchTerm: string,
): Promise<{ nodes: Node<EntityNodeData>[]; edges: Edge[] }> {
  const normalizedSearch = searchTerm.trim().toLowerCase();

  const elkGraph = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "RIGHT",
      "elk.spacing.nodeNode": "36",
      "elk.layered.spacing.nodeNodeBetweenLayers": "72",
    },
    children: entities.map((e) => ({
      id: e.id,
      width: NODE_WIDTH,
      height: NODE_HEIGHT,
    })),
    edges: edges.map((edge) => ({
      id: edge.id,
      sources: [edge.fromEntityId],
      targets: [edge.toEntityId],
    })),
  };

  const laidOut = await elk.layout(elkGraph);
  const posMap = new Map<string, { x: number; y: number }>();
  for (const child of laidOut.children ?? []) {
    posMap.set(child.id, { x: child.x ?? 0, y: child.y ?? 0 });
  }

  const nodes: Node<EntityNodeData>[] = entities.map((entity) => {
    const pos = posMap.get(entity.id) ?? { x: 0, y: 0 };
    const highlighted =
      normalizedSearch.length > 0 &&
      (entity.canonicalName.toLowerCase().includes(normalizedSearch) ||
        entity.sourceLabel.toLowerCase().includes(normalizedSearch));

    return {
      id: entity.id,
      type: "entityNode",
      position: pos,
      data: { entity, harnesses, projectRoot, highlighted },
    };
  });

  const rfEdges: Edge[] = edges.map((edge) => {
    const isJev = edge.origin === EDGE_ORIGINS.JEV;
    return {
      id: edge.id,
      source: edge.fromEntityId,
      target: edge.toEntityId,
      label: isJev ? formatProbability(edge.probability) : undefined,
      style: {
        stroke: resolveEdgeStroke(edge),
        strokeWidth: edge.brokenInHarnesses.length > 0 ? 2 : 1.5,
        strokeDasharray: isJev ? "5 4" : undefined,
      },
      labelStyle: {
        fill: "var(--foreground-muted)",
        fontSize: 11,
        fontVariantNumeric: "tabular-nums",
      },
      data: { edge },
    };
  });

  return { nodes, edges: rfEdges };
}
