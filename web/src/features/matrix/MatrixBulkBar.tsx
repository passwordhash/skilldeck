import type { JSX } from "react";
import type { Entity, HarnessDescriptor, VisibilityMode } from "@/api/types";
import { VISIBILITY_MODES } from "@/config/workbench.config";
import { getSupportedModes } from "@/shared/lib/entity.utils";

interface MatrixBulkBarProps {
  selectedEntities: Entity[];
  bulkHarnessId: string;
  onBulkHarnessChange: (value: string) => void;
  harnesses: HarnessDescriptor[];
  onBulkApply: (mode: VisibilityMode) => void;
  isBulkUpdating: boolean;
  bulkSummary: { applied: number; skipped: number } | null;
}

export function MatrixBulkBar({
  selectedEntities,
  bulkHarnessId,
  onBulkHarnessChange,
  harnesses,
  onBulkApply,
  isBulkUpdating,
  bulkSummary,
}: MatrixBulkBarProps): JSX.Element | null {
  if (selectedEntities.length === 0) {
    if (!bulkSummary) {
      return null;
    }
    return (
      <p
        role="status"
        className="rounded-md border border-border bg-surface-elevated px-3 py-1.5 text-xs text-foreground-muted tabular-nums"
      >
        Applied to {bulkSummary.applied}, skipped {bulkSummary.skipped}
      </p>
    );
  }

  const targetHarness = harnesses.find((harness) => harness.id === bulkHarnessId);
  const canApplyMode = (mode: VisibilityMode): boolean => {
    if (!targetHarness) {
      return false;
    }
    return selectedEntities.some((entity) =>
      getSupportedModes(targetHarness, entity.kind).includes(mode),
    );
  };

  return (
    <div className="flex flex-wrap items-center gap-2 rounded-md border border-accent bg-accent-soft px-3 py-1.5 text-xs">
      <span className="font-medium text-foreground tabular-nums">
        {selectedEntities.length} selected
      </span>
      {bulkSummary && (
        <span role="status" className="text-foreground-muted tabular-nums">
          Applied to {bulkSummary.applied}, skipped {bulkSummary.skipped}
        </span>
      )}
      <select
        aria-label="Bulk target harness"
        value={bulkHarnessId}
        onChange={(event) => onBulkHarnessChange(event.target.value)}
        className="min-h-9 rounded border border-border bg-surface px-2 text-xs text-foreground"
      >
        {harnesses.map((harness) => (
          <option key={harness.id} value={harness.id}>
            {harness.displayName}
          </option>
        ))}
      </select>
      <button
        type="button"
        disabled={isBulkUpdating || !canApplyMode(VISIBILITY_MODES.AUTO)}
        onClick={() => onBulkApply(VISIBILITY_MODES.AUTO)}
        className="min-h-9 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-auto hover:bg-surface-hover disabled:opacity-50"
      >
        Set AUTO
      </button>
      <button
        type="button"
        disabled={isBulkUpdating || !canApplyMode(VISIBILITY_MODES.MANUAL)}
        onClick={() => onBulkApply(VISIBILITY_MODES.MANUAL)}
        className="min-h-9 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-manual hover:bg-surface-hover disabled:opacity-50"
      >
        Set MANUAL
      </button>
      <button
        type="button"
        disabled={isBulkUpdating || !canApplyMode(VISIBILITY_MODES.OFF)}
        onClick={() => onBulkApply(VISIBILITY_MODES.OFF)}
        className="min-h-9 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-off hover:bg-surface-hover disabled:opacity-50"
      >
        Set OFF
      </button>
    </div>
  );
}
