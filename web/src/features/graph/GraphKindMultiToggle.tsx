import type { JSX } from "react";
import type { EntityKind } from "@/api/types";
import { GRAPH_ENTITY_KINDS } from "@/config/workbench.config";

const GRAPH_KIND_PLURAL_LABELS: Record<EntityKind, string> = {
  skill: "Skills",
  prompt: "Prompts",
  agent: "Agents",
  context_doc: "Context Docs",
};

interface GraphKindMultiToggleProps {
  visibleKinds: ReadonlySet<EntityKind>;
  onToggleKind: (kind: EntityKind) => void;
}

export function GraphKindMultiToggle({
  visibleKinds,
  onToggleKind,
}: GraphKindMultiToggleProps): JSX.Element {
  return (
    <div
      role="group"
      aria-label="Filter by entity types"
      className="inline-flex flex-wrap items-center gap-0.5 rounded-md border border-border bg-surface-muted p-0.5"
    >
      {GRAPH_ENTITY_KINDS.map((kind) => {
        const isActive = visibleKinds.has(kind);
        const stateClass = isActive
          ? "border-border bg-surface-elevated font-medium text-foreground"
          : "border-transparent text-foreground-muted hover:text-foreground";
        const dotClass = isActive ? "bg-accent" : "bg-border-strong opacity-50";

        return (
          <button
            key={kind}
            type="button"
            aria-pressed={isActive}
            onClick={() => onToggleKind(kind)}
            className={`${stateClass} inline-flex min-h-8 items-center gap-1.5 rounded border px-2.5 text-xs transition-colors`}
          >
            <span className={`${dotClass} h-1.5 w-1.5 rounded-full`} aria-hidden="true" />
            <span>{GRAPH_KIND_PLURAL_LABELS[kind]}</span>
          </button>
        );
      })}
    </div>
  );
}
