import type { JSX } from "react";
import { useMemo } from "react";
import type {
  EffectiveContextItem,
  HarnessDescriptor,
  VisibilityMode,
} from "@/api/types";
import { VISIBILITY_MODES } from "@/config/workbench.config";
import { getSupportedModes } from "@/shared/lib/entity.utils";
import { formatTokens } from "@/shared/lib/formatters";

interface DeadWeightColumnProps {
  items: EffectiveContextItem[];
  activeHarness: HarnessDescriptor | undefined;
  onSwitchMode: (entityId: string, mode: VisibilityMode) => void;
  isUpdating: boolean;
}

function resolveTargetMode(
  harness: HarnessDescriptor | undefined,
  kind: EffectiveContextItem["kind"],
): VisibilityMode | null {
  if (!harness) {
    return null;
  }
  const modes = getSupportedModes(harness, kind);
  if (modes.includes(VISIBILITY_MODES.MANUAL)) {
    return VISIBILITY_MODES.MANUAL;
  }
  if (modes.includes(VISIBILITY_MODES.OFF)) {
    return VISIBILITY_MODES.OFF;
  }
  return null;
}

export function DeadWeightColumn({
  items,
  activeHarness,
  onSwitchMode,
  isUpdating,
}: DeadWeightColumnProps): JSX.Element {
  const sorted = useMemo(
    () => [...items].sort((left, right) => right.descTokens - left.descTokens),
    [items],
  );

  return (
    <section className="flex flex-col rounded-md border border-border bg-surface-elevated">
      <div className="flex items-center justify-between border-b border-border px-3 py-2">
        <h3 className="text-xs font-semibold text-foreground">
          Unused Auto-Context (Dead Weight)
        </h3>
        <span className="text-xs text-foreground-muted tabular-nums">
          {sorted.length} items
        </span>
      </div>
      <div className="divide-y divide-border">
        {sorted.length === 0 && (
          <p className="p-3 text-xs text-foreground-muted">
            No unused AUTO items detected in the last 30 days.
          </p>
        )}
        {sorted.map((item) => {
          const targetMode = resolveTargetMode(activeHarness, item.kind);
          const buttonLabel =
            targetMode === VISIBILITY_MODES.MANUAL
              ? "Switch to MANUAL"
              : "Switch to OFF";
          const buttonTone =
            targetMode === VISIBILITY_MODES.MANUAL
              ? "text-status-manual"
              : "text-status-off";

          return (
            <div
              key={item.entityId}
              className="flex items-center justify-between gap-2 p-3"
            >
              <div className="min-w-0">
                <div className="truncate text-xs font-semibold text-foreground">
                  {item.canonicalName}
                </div>
                <div className="text-[11px] text-foreground-muted tabular-nums">
                  {formatTokens(item.descTokens)} burned · 0 runs (30d)
                </div>
              </div>
              {targetMode && (
                <button
                  type="button"
                  disabled={isUpdating}
                  onClick={() => onSwitchMode(item.entityId, targetMode)}
                  className={`min-h-9 shrink-0 rounded border border-border bg-surface px-2.5 text-[11px] font-medium hover:bg-surface-hover disabled:opacity-50 ${buttonTone}`}
                >
                  {buttonLabel}
                </button>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
