import type { Entity, HarnessDescriptor } from "../../api/types";
import {
  ALL_FILTER_VALUE,
  MATRIX_KIND_FILTERS,
  VISIBILITY_MODES,
} from "../../config/workbench.config";
import type { MatrixKindFilter } from "../../config/workbench.config";
import { resolveEffectiveMode } from "../../shared/lib/entity.utils";

export interface MatrixFilterParams {
  kindFilter: MatrixKindFilter;
  sourceId: string;
  domainTag: string;
  onlyUnusedAuto: boolean;
  search: string;
  projectRoot: string;
}

export function filterMatrixEntities(
  entities: Entity[],
  harnesses: HarnessDescriptor[],
  params: MatrixFilterParams,
): Entity[] {
  const term = params.search.trim().toLowerCase();

  return entities.filter((entity) => {
    if (
      params.kindFilter !== MATRIX_KIND_FILTERS.ALL &&
      entity.kind !== params.kindFilter
    ) {
      return false;
    }
    if (params.sourceId !== ALL_FILTER_VALUE && entity.sourceId !== params.sourceId) {
      return false;
    }
    if (
      params.domainTag !== ALL_FILTER_VALUE &&
      entity.domainTag !== params.domainTag
    ) {
      return false;
    }
    if (params.onlyUnusedAuto) {
      const isAutoAnywhere = harnesses.some(
        (h) =>
          resolveEffectiveMode(entity, h.id, params.projectRoot) ===
          VISIBILITY_MODES.AUTO,
      );
      if (!isAutoAnywhere || entity.activations30d > 0) {
        return false;
      }
    }
    if (term) {
      const matchesName = entity.canonicalName.toLowerCase().includes(term);
      const matchesSource = entity.sourceLabel.toLowerCase().includes(term);
      if (!matchesName && !matchesSource) {
        return false;
      }
    }
    return true;
  });
}
