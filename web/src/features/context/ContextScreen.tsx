import type { JSX } from "react";
import { useCallback, useMemo, useState } from "react";
import {
  useContextPreviewQuery,
  useSetPolicyMutation,
} from "@/api/queries";
import type { CatalogSnapshot, VisibilityMode } from "@/api/types";
import { DeadWeightColumn } from "@/features/context/DeadWeightColumn";
import { EffectiveContextColumn } from "@/features/context/EffectiveContextColumn";
import { InstructionCascade } from "@/features/context/InstructionCascade";
import { SegmentedControl } from "@/shared/components/SegmentedControl";
import type { SegmentedOption } from "@/shared/components/SegmentedControl";
import { StatusState } from "@/shared/components/StatusState";
import { WorkbenchSkeleton } from "@/shared/components/WorkbenchSkeleton";
import { resolvePolicyTarget } from "@/shared/lib/entity.utils";

interface ContextScreenProps {
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string) => void;
  onError: (message: string) => void;
}

export function ContextScreen({
  snapshot,
  projectRoot,
  onSelectEntity,
  onError,
}: ContextScreenProps): JSX.Element {
  const [selectedHarnessId, setSelectedHarnessId] = useState(
    snapshot.harnesses[0]?.id ?? "",
  );

  const activeHarnessId = selectedHarnessId || (snapshot.harnesses[0]?.id ?? "");
  const activeHarness = useMemo(
    () => snapshot.harnesses.find((harness) => harness.id === activeHarnessId),
    [snapshot.harnesses, activeHarnessId],
  );

  const previewQuery = useContextPreviewQuery(activeHarnessId, projectRoot);
  const setPolicyMutation = useSetPolicyMutation();

  const harnessOptions = useMemo<SegmentedOption<string>[]>(
    () =>
      snapshot.harnesses.map((harness) => ({
        value: harness.id,
        label: harness.displayName,
      })),
    [snapshot.harnesses],
  );

  const handleSwitchMode = useCallback(
    (entityId: string, mode: VisibilityMode): void => {
      if (!activeHarness) {
        return;
      }
      setPolicyMutation.mutate(
        {
          entityId,
          harnessId: activeHarness.id,
          ...resolvePolicyTarget(activeHarness, projectRoot),
          mode,
        },
        { onError: (error) => onError(error.message) },
      );
    },
    [activeHarness, projectRoot, setPolicyMutation, onError],
  );

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-elevated px-3 py-2">
        <SegmentedControl
          options={harnessOptions}
          value={activeHarnessId}
          onChange={setSelectedHarnessId}
          ariaLabel="Context preview harness"
        />
        <span className="truncate font-mono text-xs text-foreground-muted">
          Scope: {projectRoot || "Global Only"}
        </span>
      </div>

      <div className="flex-1 overflow-auto p-3">
        {snapshot.harnesses.length === 0 && (
          <StatusState
            variant="empty"
            title="No harnesses detected"
            description="Run Rescan to detect installed harnesses and preview their context."
          />
        )}
        {snapshot.harnesses.length > 0 && previewQuery.isLoading && (
          <WorkbenchSkeleton rows={5} />
        )}
        {snapshot.harnesses.length > 0 && previewQuery.isError && (
          <StatusState
            variant="error"
            title="Failed to load context preview"
            description="Could not compute effective context for this harness."
            actionLabel="Retry"
            onAction={() => void previewQuery.refetch()}
          />
        )}
        {snapshot.harnesses.length > 0 && previewQuery.data && (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
            <InstructionCascade
              layers={previewQuery.data.layers}
              instructionTokens={previewQuery.data.instructionTokens}
            />
            <EffectiveContextColumn
              preview={previewQuery.data}
              onSelectEntity={onSelectEntity}
            />
            <DeadWeightColumn
              items={previewQuery.data.deadWeightItems}
              activeHarness={activeHarness}
              onSwitchMode={handleSwitchMode}
              isUpdating={setPolicyMutation.isPending}
            />
          </div>
        )}
      </div>
    </div>
  );
}
