import type { JSX } from "react";

interface GraphToolbarTogglesProps {
  onlyBrokenOrConflicts: boolean;
  onToggleBrokenOrConflicts: () => void;
  hideBuiltin: boolean;
  onToggleHideBuiltin: () => void;
}

export function GraphToolbarToggles({
  onlyBrokenOrConflicts,
  onToggleBrokenOrConflicts,
  hideBuiltin,
  onToggleHideBuiltin,
}: GraphToolbarTogglesProps): JSX.Element {
  return (
    <div className="flex items-center gap-2">
      <button
        type="button"
        aria-pressed={onlyBrokenOrConflicts}
        onClick={onToggleBrokenOrConflicts}
        className={`min-h-9 rounded-md border px-2.5 text-xs font-medium ${
          onlyBrokenOrConflicts
            ? "border-status-danger bg-status-danger-soft text-status-danger"
            : "border-border bg-surface text-foreground hover:bg-surface-hover"
        }`}
      >
        Only Broken / Conflicts
      </button>

      <button
        type="button"
        aria-pressed={hideBuiltin}
        onClick={onToggleHideBuiltin}
        className={`min-h-9 rounded-md border px-2.5 text-xs font-medium ${
          hideBuiltin
            ? "border-accent bg-accent-soft text-accent"
            : "border-border bg-surface text-foreground hover:bg-surface-hover"
        }`}
      >
        Hide Built-in
      </button>
    </div>
  );
}
