import type { JSX } from "react";
import { useMemo, useState } from "react";
import { AlertTriangle } from "lucide-react";
import type { ContextPreview, EffectiveContextItem } from "@/api/types";
import { CONTEXT_SECTIONS } from "@/config/workbench.config";
import type { ContextSection } from "@/config/workbench.config";
import { SegmentedControl } from "@/shared/components/SegmentedControl";
import type { SegmentedOption } from "@/shared/components/SegmentedControl";
import { formatCount, formatTokens } from "@/shared/lib/formatters";

interface EffectiveContextColumnProps {
  preview: ContextPreview;
  onSelectEntity: (entityId: string) => void;
}

function selectItems(
  preview: ContextPreview,
  section: ContextSection,
): EffectiveContextItem[] {
  switch (section) {
    case CONTEXT_SECTIONS.AUTO:
      return preview.autoItems;
    case CONTEXT_SECTIONS.MANUAL:
      return preview.manualItems;
    case CONTEXT_SECTIONS.SHADOWED:
      return preview.shadowedItems;
    case CONTEXT_SECTIONS.OFF:
      return preview.offItems;
  }
}

export function EffectiveContextColumn({
  preview,
  onSelectEntity,
}: EffectiveContextColumnProps): JSX.Element {
  const [section, setSection] = useState<ContextSection>(CONTEXT_SECTIONS.AUTO);

  const options = useMemo<SegmentedOption<ContextSection>[]>(
    () => [
      { value: CONTEXT_SECTIONS.AUTO, label: `AUTO (${String(preview.autoItems.length)})` },
      { value: CONTEXT_SECTIONS.MANUAL, label: `MANUAL (${String(preview.manualItems.length)})` },
      { value: CONTEXT_SECTIONS.SHADOWED, label: `SHADOWED (${String(preview.shadowedItems.length)})` },
      { value: CONTEXT_SECTIONS.OFF, label: `OFF (${String(preview.offItems.length)})` },
    ],
    [
      preview.autoItems.length,
      preview.manualItems.length,
      preview.shadowedItems.length,
      preview.offItems.length,
    ],
  );

  const items = useMemo(() => selectItems(preview, section), [preview, section]);

  return (
    <section className="flex flex-col rounded-md border border-border bg-surface-elevated">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2">
        <h3 className="text-xs font-semibold text-foreground">Effective Context</h3>
        <span className="text-xs font-semibold text-foreground tabular-nums">
          Total Startup: {formatTokens(preview.totalStartupTokens)}
        </span>
      </div>

      {preview.nameConflicts.length > 0 && (
        <div className="flex items-start gap-2 border-b border-border bg-status-warning-soft px-3 py-2 text-xs text-status-warning">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <div>Name conflicts: {preview.nameConflicts.join(", ")}</div>
        </div>
      )}

      <div className="border-b border-border p-2 tabular-nums">
        <SegmentedControl
          options={options}
          value={section}
          onChange={setSection}
          ariaLabel="Effective context section"
          compact
        />
      </div>

      <div className="divide-y divide-border">
        {items.length === 0 && (
          <p className="p-3 text-xs text-foreground-muted">No items in this bucket.</p>
        )}
        {items.map((item) => (
          <div key={`${item.entityId}-${item.sourcePath}`} className="p-3">
            <div className="flex items-center justify-between gap-2">
              <button
                type="button"
                onClick={() => onSelectEntity(item.entityId)}
                className="min-h-9 truncate text-start text-xs font-semibold text-foreground hover:text-accent"
              >
                {item.canonicalName}
              </button>
              <span className="shrink-0 text-[11px] text-foreground-muted tabular-nums">
                {formatTokens(item.descTokens)} · {formatCount(item.activations30d)} runs
              </span>
            </div>
            {item.isShadowed && item.shadowedByPath && (
              <p className="mt-1 truncate font-mono text-[11px] text-status-warning">
                Shadowed by: {item.shadowedByPath}
              </p>
            )}
          </div>
        ))}
      </div>
    </section>
  );
}
