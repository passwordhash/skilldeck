import type {
  DoctorIssue,
  Entity,
  EntityKind,
  GraphEdge,
  VisibilityMode,
} from "@/api/types";
import {
  ALL_FILTER_VALUE,
  EDGE_KINDS,
  EDGE_ORIGINS,
  EDGE_VERDICTS,
  VISIBILITY_MODES,
} from "@/config/workbench.config";
import { resolveEffectiveMode } from "@/shared/lib/entity.utils";

export interface GraphFilters {
  visibleKinds: ReadonlySet<EntityKind>;
  jevThreshold: number;
  harnessId: string;
  domainTag: string;
  onlyBrokenOrConflicts: boolean;
  hideBuiltin: boolean;
}

function mergeCollisionEdges(
  entities: Entity[],
  edges: GraphEdge[],
  doctorIssues: DoctorIssue[],
): GraphEdge[] {
  const byName = new Map(entities.map((entity) => [entity.canonicalName, entity.id]));
  const existingPairs = new Set<string>();
  for (const edge of edges) {
    if (edge.edgeKind === EDGE_KINDS.CONFLICTS_WITH) {
      existingPairs.add(`${edge.fromEntityId}:${edge.toEntityId}`);
      existingPairs.add(`${edge.toEntityId}:${edge.fromEntityId}`);
    }
  }
  const merged = [...edges];
  for (const issue of doctorIssues) {
    if (issue.kind !== "trigger_collision") {
      continue;
    }
    const targetId = byName.get(issue.dependencyName);
    if (!issue.entityId || !targetId || issue.entityId === targetId) {
      continue;
    }
    const pairKey = `${issue.entityId}:${targetId}`;
    if (existingPairs.has(pairKey)) {
      continue;
    }
    existingPairs.add(pairKey);
    existingPairs.add(`${targetId}:${issue.entityId}`);
    merged.push({
      id: `collision-${issue.id}`,
      fromEntityId: issue.entityId,
      toEntityId: targetId,
      targetSlug: issue.dependencyName,
      edgeKind: EDGE_KINDS.CONFLICTS_WITH,
      origin: EDGE_ORIGINS.JEV,
      probability: 1,
      blockId: "",
      lineStart: 0,
      lineEnd: 0,
      quoteText: issue.detail,
      sourceSha256: "",
      verdict: "",
      brokenInHarnesses: [],
    });
  }
  return merged;
}

export function filterGraphData(
  entities: Entity[],
  edges: GraphEdge[],
  doctorIssues: DoctorIssue[],
  filters: GraphFilters,
  projectRoot: string,
): { entities: Entity[]; edges: GraphEdge[] } {
  const allEdges = mergeCollisionEdges(entities, edges, doctorIssues);
  const visibleEdges = allEdges.filter((edge) => {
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
    if (!filters.visibleKinds.has(entity.kind)) {
      return false;
    }
    if (filters.hideBuiltin && entity.isBuiltin) {
      return false;
    }
    if (filters.domainTag !== ALL_FILTER_VALUE && entity.domainTag !== filters.domainTag) {
      return false;
    }
    if (filters.harnessId !== ALL_FILTER_VALUE) {
      const mode: VisibilityMode = resolveEffectiveMode(entity, filters.harnessId, projectRoot);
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

  const entityIdSet = new Set(visibleEntities.map((entity) => entity.id));
  const finalEdges = visibleEdges.filter(
    (edge) => entityIdSet.has(edge.fromEntityId) && entityIdSet.has(edge.toEntityId),
  );
  return { entities: visibleEntities, edges: finalEdges };
}

export function collectHighlightedEntityIds(entities: Entity[], searchTerm: string): Set<string> {
  const normalized = searchTerm.trim().toLowerCase();
  const ids = new Set<string>();
  if (!normalized) {
    return ids;
  }
  for (const entity of entities) {
    if (
      entity.canonicalName.toLowerCase().includes(normalized) ||
      entity.sourceLabel.toLowerCase().includes(normalized)
    ) {
      ids.add(entity.id);
    }
  }
  return ids;
}
