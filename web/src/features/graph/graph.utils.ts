import ELK from "elkjs/lib/elk.bundled.js";
import { MarkerType } from "@xyflow/react";
import type { Edge, Node } from "@xyflow/react";
import type { Entity, GraphEdge, HarnessDescriptor } from "@/api/types";
import {
  EDGE_KINDS,
  EDGE_ORIGINS,
  ENTITY_KINDS,
} from "@/config/workbench.config";
import { formatProbability } from "@/shared/lib/formatters";

export { collectHighlightedEntityIds } from "@/features/graph/graph.filter";
export { filterGraphData } from "@/features/graph/graph.filter";
export type { GraphFilters } from "@/features/graph/graph.filter";

export interface EntityNodeData extends Record<string, unknown> {
  entity: Entity;
  harnesses: HarnessDescriptor[];
  projectRoot: string;
  highlighted: boolean;
}

const elk = new ELK();
const NODE_WIDTH = 240;
const NODE_HEIGHT = 86;

function resolveLayerIndex(entity: Entity, orchestratorIds: Set<string>): number {
  if (entity.kind === ENTITY_KINDS.PROMPT) {
    return 0;
  }
  if (entity.kind === ENTITY_KINDS.AGENT) {
    return 3;
  }
  if (entity.kind === ENTITY_KINDS.SKILL && orchestratorIds.has(entity.id)) {
    return 1;
  }
  return 2;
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
): Promise<{ nodes: Node<EntityNodeData>[]; edges: Edge[] }> {
  const orchestratorIds = new Set<string>();
  for (const edge of edges) {
    if (
      edge.edgeKind === EDGE_KINDS.SPAWNS_AGENT ||
      edge.edgeKind === EDGE_KINDS.MANDATORY_INVOKE
    ) {
      orchestratorIds.add(edge.fromEntityId);
    }
  }

  const elkGraph = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "RIGHT",
      "elk.partitioning.activate": "true",
      "elk.spacing.nodeNode": "36",
      "elk.layered.spacing.nodeNodeBetweenLayers": "72",
    },
    children: entities.map((entity) => ({
      id: entity.id,
      width: NODE_WIDTH,
      height: NODE_HEIGHT,
      layoutOptions: {
        "elk.partitioning.partition": String(resolveLayerIndex(entity, orchestratorIds)),
      },
    })),
    edges: edges.map((edge) => ({
      id: edge.id,
      sources: [edge.fromEntityId],
      targets: [edge.toEntityId],
    })),
  };

  const laidOut = await elk.layout(elkGraph);
  const positionMap = new Map<string, { x: number; y: number }>();
  for (const child of laidOut.children ?? []) {
    positionMap.set(child.id, { x: child.x ?? 0, y: child.y ?? 0 });
  }

  const nodes: Node<EntityNodeData>[] = entities.map((entity) => ({
    id: entity.id,
    type: "entityNode",
    position: positionMap.get(entity.id) ?? { x: 0, y: 0 },
    data: { entity, harnesses, projectRoot, highlighted: false },
  }));

  const flowEdges: Edge[] = edges.map((edge) => {
    const isJev = edge.origin === EDGE_ORIGINS.JEV;
    const isConflict = edge.edgeKind === EDGE_KINDS.CONFLICTS_WITH;
    const stroke = resolveEdgeStroke(edge);
    const arrow = { type: MarkerType.ArrowClosed, color: stroke };
    return {
      id: edge.id,
      source: edge.fromEntityId,
      target: edge.toEntityId,
      label: isJev ? formatProbability(edge.probability) : undefined,
      markerStart: isConflict ? arrow : undefined,
      markerEnd: arrow,
      style: {
        stroke,
        strokeWidth: edge.brokenInHarnesses.length > 0 || isConflict ? 2 : 1.5,
        strokeDasharray: isJev ? "5 4" : undefined,
      },
      labelStyle: {
        fill: "var(--foreground)",
        fontSize: 11,
        fontVariantNumeric: "tabular-nums",
      },
      labelBgStyle: {
        fill: "var(--surface-elevated)",
        stroke: "var(--border-strong)",
        strokeWidth: 1,
      },
      labelBgPadding: [5, 3],
      labelBgBorderRadius: 4,
      data: { edge },
    };
  });

  return { nodes, edges: flowEdges };
}

export function mergeNodePositions(
  nodes: Node<EntityNodeData>[],
  positions: Map<string, { x: number; y: number }>,
): Node<EntityNodeData>[] {
  if (positions.size === 0) {
    return nodes;
  }
  return nodes.map((node) => {
    const moved = positions.get(node.id);
    return moved ? { ...node, position: moved } : node;
  });
}
