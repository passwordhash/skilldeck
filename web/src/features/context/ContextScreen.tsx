import type { JSX } from "react";
import { useCallback, useMemo, useState } from "react";
import {
  useContextPreviewQuery,
  useSetPolicyMutation,
} from "../../api/queries";
import type { CatalogSnapshot } from "../../api/types";
import { VISIBILITY_MODES } from "../../config/workbench.config";
import { SegmentedControl } from "../../shared/components/SegmentedControl";
import type { SegmentedOption } from "../../shared/components/SegmentedControl";
import { StatusState } from "../../shared/components/StatusState";
import { WorkbenchSkeleton } from "../../shared/components/WorkbenchSkeleton";
import { resolvePolicyScope } from "../../shared/lib/entity.utils";
import { DeadWeightColumn } from "./DeadWeightColumn";
import { EffectiveContextColumn } from "./EffectiveContextColumn";
import { InstructionCascade } from "./InstructionCascade";

interface ContextScreenProps {
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string) => void;
}

export function ContextScreen({
  snapshot,
  projectRoot,
  onSelectEntity,
}: ContextScreenProps): JSX.Element {
  const [selectedHarnessId, setSelectedHarnessId] = useState(
    snapshot.harnesses[0]?.id ?? "",
  );

  const activeHarnessId = selectedHarnessId || (snapshot.harnesses[0]?.id ?? "");
  const activeHarness = useMemo(
    () => snapshot.harnesses.find((h) => h.id === activeHarnessId),
    [snapshot.harnesses, activeHarnessId],
  );

  const previewQuery = useContextPreviewQuery(activeHarnessId, projectRoot);
  const setPolicyMutation = useSetPolicyMutation();

  const harnessOptions = useMemo<SegmentedOption<string>[]>(
    () =>
      snapshot.harnesses.map((h) => ({
        value: h.id,
        label: h.displayName,
      })),
    [snapshot.harnesses],
  );

  const handleSwitchToManual = useCallback(
    (entityId: string): void => {
      if (!activeHarness) {
        return;
      }
      setPolicyMutation.mutate({
        entityId,
        harnessId: activeHarness.id,
        scope: resolvePolicyScope(activeHarness, projectRoot),
        projectRoot,
        mode: VISIBILITY_MODES.MANUAL,
      });
    },
    [activeHarness, projectRoot, setPolicyMutation],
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
        {previewQuery.isLoading && <WorkbenchSkeleton rows={5} />}
        {previewQuery.isError && (
          <StatusState
            variant="error"
            title="Failed to load context preview"
            description="Could not compute effective context for this harness."
            actionLabel="Retry"
            onAction={() => void previewQuery.refetch()}
          />
        )}
        {previewQuery.data && (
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
              onSwitchToManual={handleSwitchToManual}
              isUpdating={setPolicyMutation.isPending}
            />
          </div>
        )}
      </div>
    </div>
  );
}
