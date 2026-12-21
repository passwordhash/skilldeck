import type { JSX } from "react";
import { memo } from "react";
import { Handle, Position } from "@xyflow/react";
import type { NodeProps } from "@xyflow/react";
import { AlertTriangle, GitBranch } from "lucide-react";
import type { VisibilityMode } from "@/api/types";
import { ENTITY_KIND_LABELS } from "@/config/labels.config";
import { VISIBILITY_MODES } from "@/config/workbench.config";
import type { EntityNodeData } from "@/features/graph/graph.utils";
import { resolveEffectiveMode } from "@/shared/lib/entity.utils";
import { formatCount } from "@/shared/lib/formatters";

function getBadgeClass(mode: VisibilityMode): string {
  switch (mode) {
    case VISIBILITY_MODES.AUTO:
      return "border-status-auto bg-status-auto-soft text-status-auto";
    case VISIBILITY_MODES.MANUAL:
      return "border-status-manual bg-status-manual-soft text-status-manual";
    case VISIBILITY_MODES.OFF:
      return "border-border bg-surface-muted text-foreground-muted";
  }
}

function EntityNodeBase({ data }: NodeProps): JSX.Element {
  const { entity, harnesses, projectRoot, highlighted } = data as EntityNodeData;
  const ringClass = highlighted
    ? "border-accent ring-2 ring-accent/40"
    : "border-border";

  return (
    <div
      className={`w-[240px] rounded-md border bg-surface-elevated px-3 py-2 text-start ${ringClass}`}
    >
      <Handle type="target" position={Position.Left} className="h-2 w-2 bg-border-strong" />
      <div className="flex items-center justify-between gap-2">
        <span className="rounded bg-surface-muted px-1.5 py-0.5 text-[10px] font-medium text-foreground-muted">
          {ENTITY_KIND_LABELS[entity.kind]}
        </span>
        <div className="flex items-center gap-1.5">
          {entity.hasBrokenDeps && (
            <AlertTriangle
              role="img"
              aria-label="Broken dependency"
              className="h-3.5 w-3.5 text-status-danger"
            />
          )}
          {entity.hasDrift && (
            <GitBranch
              role="img"
              aria-label="Split-brain drift"
              className="h-3.5 w-3.5 text-status-warning"
            />
          )}
          <span className="text-[11px] text-foreground-muted tabular-nums">
            {formatCount(entity.activations30d)} runs
          </span>
        </div>
      </div>

      <div className="mt-1 truncate text-xs font-semibold text-foreground">
        {entity.canonicalName}
      </div>

      <div className="mt-1.5 flex items-center justify-between gap-2">
        <span className="truncate text-[11px] text-foreground-muted">
          {entity.sourceLabel}
        </span>
        <div className="flex items-center gap-1">
          {harnesses.map((harness) => {
            const mode = resolveEffectiveMode(entity, harness.id, projectRoot);
            const letter = harness.displayName.slice(0, 1).toUpperCase();
            return (
              <span
                key={harness.id}
                title={`${harness.displayName}: ${mode}`}
                className={`inline-flex h-4 w-4 items-center justify-center rounded border text-[9px] font-semibold ${getBadgeClass(mode)}`}
              >
                {letter}
              </span>
            );
          })}
        </div>
      </div>
      <Handle type="source" position={Position.Right} className="h-2 w-2 bg-border-strong" />
    </div>
  );
}

export const EntityNode = memo(EntityNodeBase);
