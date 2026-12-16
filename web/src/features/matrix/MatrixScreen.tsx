import type { JSX } from "react";
import { useCallback, useMemo, useState } from "react";
import {
  useBulkPolicyMutation,
  useSetPolicyMutation,
} from "../../api/queries";
import type {
  CatalogSnapshot,
  Entity,
  HarnessDescriptor,
  SetPolicyIn,
  VisibilityMode,
} from "../../api/types";
import {
  ALL_FILTER_VALUE,
  MATRIX_KIND_FILTERS,
} from "../../config/workbench.config";
import type { MatrixKindFilter } from "../../config/workbench.config";
import { StatusState } from "../../shared/components/StatusState";
import { useDebouncedValue } from "../../shared/hooks/useDebouncedValue";
import {
  collectDomainTags,
  resolvePolicyScope,
} from "../../shared/lib/entity.utils";
import { filterMatrixEntities } from "./matrix.utils";
import { MatrixTable } from "./MatrixTable";
import { MatrixToolbar } from "./MatrixToolbar";

interface MatrixScreenProps {
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string) => void;
}

export function MatrixScreen({
  snapshot,
  projectRoot,
  onSelectEntity,
}: MatrixScreenProps): JSX.Element {
  const [search, setSearch] = useState("");
  const [kindFilter, setKindFilter] = useState<MatrixKindFilter>(
    MATRIX_KIND_FILTERS.ALL,
  );
  const [sourceId, setSourceId] = useState(ALL_FILTER_VALUE);
  const [domainTag, setDomainTag] = useState(ALL_FILTER_VALUE);
  const [onlyUnusedAuto, setOnlyUnusedAuto] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [bulkHarnessId, setBulkHarnessId] = useState(
    snapshot.harnesses[0]?.id ?? "",
  );

  const debouncedSearch = useDebouncedValue(search);
  const setPolicyMutation = useSetPolicyMutation();
  const bulkMutation = useBulkPolicyMutation();

  const domainTags = useMemo(
    () => collectDomainTags(snapshot.entities),
    [snapshot.entities],
  );

  const filteredEntities = useMemo(
    () =>
      filterMatrixEntities(snapshot.entities, snapshot.harnesses, {
        kindFilter,
        sourceId,
        domainTag,
        onlyUnusedAuto,
        search: debouncedSearch,
        projectRoot,
      }),
    [
      snapshot.entities,
      snapshot.harnesses,
      kindFilter,
      sourceId,
      domainTag,
      onlyUnusedAuto,
      debouncedSearch,
      projectRoot,
    ],
  );

  const handleToggleSelect = useCallback((entityId: string): void => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(entityId)) {
        next.delete(entityId);
      } else {
        next.add(entityId);
      }
      return next;
    });
  }, []);

  const handleModeChange = useCallback(
    (entity: Entity, harness: HarnessDescriptor, mode: VisibilityMode): void => {
      setPolicyMutation.mutate({
        entityId: entity.id,
        harnessId: harness.id,
        scope: resolvePolicyScope(harness, projectRoot),
        projectRoot,
        mode,
      });
    },
    [projectRoot, setPolicyMutation],
  );

  const handleBulkApply = useCallback(
    (mode: VisibilityMode): void => {
      const targetHarness = snapshot.harnesses.find((h) => h.id === bulkHarnessId);
      if (!targetHarness || selectedIds.size === 0) {
        return;
      }
      const scope = resolvePolicyScope(targetHarness, projectRoot);
      const items: SetPolicyIn[] = Array.from(selectedIds).map((entityId) => ({
        entityId,
        harnessId: targetHarness.id,
        scope,
        projectRoot,
        mode,
      }));
      bulkMutation.mutate(items, {
        onSuccess: () => setSelectedIds(new Set()),
      });
    },
    [snapshot.harnesses, bulkHarnessId, selectedIds, projectRoot, bulkMutation],
  );

  const handleResetFilters = useCallback((): void => {
    setSearch("");
    setKindFilter(MATRIX_KIND_FILTERS.ALL);
    setSourceId(ALL_FILTER_VALUE);
    setDomainTag(ALL_FILTER_VALUE);
    setOnlyUnusedAuto(false);
  }, []);

  const isEmpty = snapshot.entities.length === 0;
  const isFilteredEmpty = !isEmpty && filteredEntities.length === 0;

  return (
    <div className="flex h-full flex-col">
      <MatrixToolbar
        search={search}
        onSearchChange={setSearch}
        kindFilter={kindFilter}
        onKindFilterChange={setKindFilter}
        sourceId={sourceId}
        onSourceChange={setSourceId}
        sources={snapshot.sources}
        domainTag={domainTag}
        onDomainTagChange={setDomainTag}
        domainTags={domainTags}
        onlyUnusedAuto={onlyUnusedAuto}
        onToggleUnusedAuto={() => setOnlyUnusedAuto((v) => !v)}
        selectedCount={selectedIds.size}
        bulkHarnessId={bulkHarnessId || (snapshot.harnesses[0]?.id ?? "")}
        onBulkHarnessChange={setBulkHarnessId}
        harnesses={snapshot.harnesses}
        onBulkApply={handleBulkApply}
        isBulkUpdating={bulkMutation.isPending}
      />

      <div className="flex-1 overflow-auto p-3">
        {isEmpty && (
          <StatusState
            variant="empty"
            title="No entities in catalog"
            description="Run Rescan to discover skills, prompts, and agents."
          />
        )}
        {isFilteredEmpty && (
          <StatusState
            variant="filtered-empty"
            title="No entities match these filters"
            description="Clear your search or filter selections to view all entities."
            actionLabel="Reset Filters"
            onAction={handleResetFilters}
          />
        )}
        {!isEmpty && !isFilteredEmpty && (
          <MatrixTable
            entities={filteredEntities}
            harnesses={snapshot.harnesses}
            projectRoot={projectRoot}
            selectedIds={selectedIds}
            onToggleSelect={handleToggleSelect}
            onSelectEntity={onSelectEntity}
            onModeChange={handleModeChange}
            isUpdating={setPolicyMutation.isPending}
          />
        )}
      </div>
    </div>
  );
}
