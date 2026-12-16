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

interface MatrixRowProps {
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

function MatrixRowBase({
  entity,
  harnesses,
  projectRoot,
  selected,
  onToggleSelect,
  onSelectEntity,
  onModeChange,
  isUpdating,
}: MatrixRowProps): JSX.Element {
  return (
    <tr className="border-b border-border bg-surface-elevated hover:bg-surface-hover">
      <td className="w-10 px-3 py-2">
        <input
          type="checkbox"
          aria-label={`Select ${entity.canonicalName}`}
          checked={selected}
          onChange={() => onToggleSelect(entity.id)}
          className="h-4 w-4 rounded border-border"
        />
      </td>
      <td className="px-3 py-2 text-start">
        <button
          type="button"
          onClick={() => onSelectEntity(entity.id)}
          className="min-h-9 text-start text-xs font-semibold text-foreground hover:text-accent"
        >
          {entity.canonicalName}
        </button>
        <div className="flex items-center gap-1.5 text-[11px] text-foreground-muted">
          <span>{ENTITY_KIND_LABELS[entity.kind]}</span>
          <span>·</span>
          <span className="truncate">{entity.sourceLabel}</span>
        </div>
      </td>
      {harnesses.map((harness) => {
        const modes = getSupportedModes(harness, entity.kind);
        const value = resolveEffectiveMode(entity, harness.id, projectRoot);
        return (
          <td key={harness.id} className="px-3 py-2">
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
          </td>
        );
      })}
      <td className="px-3 py-2 text-end text-xs text-foreground-muted tabular-nums">
        {formatTokens(entity.descTokens)}
      </td>
      <td className="px-3 py-2 text-end text-xs text-foreground-muted tabular-nums">
        {formatCount(entity.activations30d)}
      </td>
    </tr>
  );
}

export const MatrixRow = memo(MatrixRowBase);
