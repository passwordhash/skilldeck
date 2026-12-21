import type { JSX } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useBulkPolicyMutation, useSetPolicyMutation } from "@/api/queries";
import type {
  CatalogSnapshot,
  Entity,
  HarnessDescriptor,
  VisibilityMode,
} from "@/api/types";
import { ALL_FILTER_VALUE, MATRIX_KIND_FILTERS } from "@/config/workbench.config";
import type { MatrixKindFilter } from "@/config/workbench.config";
import {
  buildBulkPolicyItems,
  filterMatrixEntities,
} from "@/features/matrix/matrix.utils";
import { MatrixTable } from "@/features/matrix/MatrixTable";
import { MatrixToolbar } from "@/features/matrix/MatrixToolbar";
import { StatusState } from "@/shared/components/StatusState";
import { useDebouncedValue } from "@/shared/hooks/useDebouncedValue";
import { collectDomainTags, resolvePolicyTarget } from "@/shared/lib/entity.utils";

interface MatrixScreenProps {
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string) => void;
  onError: (message: string) => void;
}

export function MatrixScreen({
  snapshot,
  projectRoot,
  onSelectEntity,
  onError,
}: MatrixScreenProps): JSX.Element {
  const [search, setSearch] = useState("");
  const [kindFilter, setKindFilter] = useState<MatrixKindFilter>(MATRIX_KIND_FILTERS.ALL);
  const [sourceId, setSourceId] = useState(ALL_FILTER_VALUE);
  const [domainTag, setDomainTag] = useState(ALL_FILTER_VALUE);
  const [onlyUnusedAuto, setOnlyUnusedAuto] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [bulkHarnessId, setBulkHarnessId] = useState(snapshot.harnesses[0]?.id ?? "");
  const [bulkSummary, setBulkSummary] = useState<{ applied: number; skipped: number } | null>(
    null,
);

  const debouncedSearch = useDebouncedValue(search);
  const setPolicyMutation = useSetPolicyMutation();
  const bulkMutation = useBulkPolicyMutation();

  const domainTags = useMemo(() => collectDomainTags(snapshot.entities), [snapshot.entities]);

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

  const selectedEntities = useMemo(
    () => snapshot.entities.filter((entity) => selectedIds.has(entity.id)),
    [snapshot.entities, selectedIds],
  );

  const activeBulkHarnessId = bulkHarnessId || (snapshot.harnesses[0]?.id ?? "");

  // The summary describes one bulk run against one target; a different project or harness
  // makes it stale.
  useEffect(() => {
    setBulkSummary(null);
  }, [projectRoot, activeBulkHarnessId]);

  const handleToggleSelect = useCallback((entityId: string): void => {
    setBulkSummary(null);
    setSelectedIds((previous) => {
      const next = new Set(previous);
      if (next.has(entityId)) {
        next.delete(entityId);
      } else {
        next.add(entityId);
      }
      return next;
    });
  }, []);

  const handleToggleUnusedAuto = useCallback((): void => {
    setOnlyUnusedAuto((previous) => !previous);
  }, []);

  const handleModeChange = useCallback(
    (entity: Entity, harness: HarnessDescriptor, mode: VisibilityMode): void => {
      setPolicyMutation.mutate(
        {
          entityId: entity.id,
          harnessId: harness.id,
          ...resolvePolicyTarget(harness, projectRoot),
          mode,
        },
        { onError: (error) => onError(error.message) },
      );
    },
    [projectRoot, setPolicyMutation, onError],
  );

  const handleBulkApply = useCallback(
    (mode: VisibilityMode): void => {
      const targetHarness = snapshot.harnesses.find(
        (harness) => harness.id === activeBulkHarnessId,
      );
      const items = buildBulkPolicyItems(selectedEntities, targetHarness, projectRoot, mode);
      const skipped = selectedEntities.length - items.length;
      if (items.length === 0) {
        setBulkSummary({ applied: 0, skipped });
        setSelectedIds(new Set());
        return;
      }
      bulkMutation.mutate(items, {
        onSuccess: (result) => {
          setBulkSummary({
            applied: result.updatedCount,
            skipped: selectedEntities.length - result.updatedCount,
          });
          setSelectedIds(new Set());
        },
        onError: (error) => onError(error.message),
      });
    },
    [snapshot.harnesses, activeBulkHarnessId, selectedEntities, projectRoot, bulkMutation, onError],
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
        onToggleUnusedAuto={handleToggleUnusedAuto}
        selectedEntities={selectedEntities}
        bulkHarnessId={activeBulkHarnessId}
        onBulkHarnessChange={setBulkHarnessId}
        harnesses={snapshot.harnesses}
        onBulkApply={handleBulkApply}
        isBulkUpdating={bulkMutation.isPending}
        bulkSummary={bulkSummary}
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
