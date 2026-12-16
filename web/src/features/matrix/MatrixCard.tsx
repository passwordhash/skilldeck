import type { JSX } from "react";
import { memo } from "react";
import type { Entity, HarnessDescriptor, VisibilityMode } from "@/api/types";
import { ENTITY_KIND_LABELS } from "@/config/labels.config";
import { ModeSwitcher } from "@/shared/components/ModeSwitcher";
import {
  getSupportedModes,
  resolveEffectiveMode,
} from "@/shared/lib/entity.utils";
import { formatCount, formatTokens } from "@/shared/lib/formatters";

interface MatrixCardProps {
  entity: Entity;
  harnesses: HarnessDescriptor[];
  projectRoot: string;
  selected: boolean;
  onToggleSelect: (entityId: string) => void;
  onSelectEntity: (entityId: string) => void;
  onModeChange: (
    entity: Entity,
    harness: HarnessDescriptor,
    mode: VisibilityMode,
  ) => void;
  isUpdating: boolean;
}

function MatrixCardBase({
  entity,
  harnesses,
  projectRoot,
  selected,
  onToggleSelect,
  onSelectEntity,
  onModeChange,
  isUpdating,
}: MatrixCardProps): JSX.Element {
  return (
    <div className="space-y-2 rounded-md border border-border bg-surface-elevated p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-start gap-2">
          <input
            type="checkbox"
            aria-label={`Select ${entity.canonicalName}`}
            checked={selected}
            onChange={() => onToggleSelect(entity.id)}
            className="mt-2.5 h-4 w-4 rounded border-border"
          />
          <div>
            <button
              type="button"
              onClick={() => onSelectEntity(entity.id)}
              className="min-h-9 text-start text-xs font-semibold text-foreground hover:text-accent"
            >
              {entity.canonicalName}
            </button>
            <p className="text-[11px] text-foreground-muted">
              {ENTITY_KIND_LABELS[entity.kind]} · {entity.sourceLabel}
            </p>
          </div>
        </div>
        <span className="text-[11px] text-foreground-muted tabular-nums">
          {formatTokens(entity.descTokens)} · {formatCount(entity.activations30d)} runs
        </span>
      </div>

      <div className="space-y-1.5 border-t border-border pt-2">
        {harnesses.map((harness) => {
          const modes = getSupportedModes(harness, entity.kind);
          const value = resolveEffectiveMode(entity, harness.id, projectRoot);
          return (
            <div key={harness.id} className="flex items-center justify-between gap-2">
              <span className="text-xs text-foreground-muted">{harness.displayName}</span>
              {modes.length === 0 ? (
                <span className="rounded bg-surface-muted px-2 py-1 text-[11px] text-foreground-muted">
                  Unsupported
                </span>
              ) : (
                <ModeSwitcher
                  modes={modes}
                  value={value}
                  onChange={(mode) => onModeChange(entity, harness, mode)}
                  ariaLabel={`${harness.displayName} mode for ${entity.canonicalName}`}
                  disabled={isUpdating}
                />
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

export const MatrixCard = memo(MatrixCardBase);
