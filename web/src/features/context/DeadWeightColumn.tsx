import type { JSX } from "react";
import type { EffectiveContextItem } from "../../api/types";
import { formatTokens } from "../../shared/lib/formatters";

interface DeadWeightColumnProps {
  items: EffectiveContextItem[];
  onSwitchToManual: (entityId: string) => void;
  isUpdating: boolean;
}

export function DeadWeightColumn({
  items,
  onSwitchToManual,
  isUpdating,
}: DeadWeightColumnProps): JSX.Element {
  const sorted = [...items].sort((a, b) => b.descTokens - a.descTokens);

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
        {sorted.map((item) => (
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
            <button
              type="button"
              disabled={isUpdating}
              onClick={() => onSwitchToManual(item.entityId)}
              className="min-h-8 shrink-0 rounded border border-border bg-surface px-2.5 text-[11px] font-medium text-status-manual hover:bg-surface-hover disabled:opacity-50"
            >
              Switch to MANUAL
            </button>
          </div>
        ))}
      </div>
    </section>
  );
}
