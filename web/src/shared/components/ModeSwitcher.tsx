import type { JSX } from "react";
import type { VisibilityMode } from "../../api/types";
import { VISIBILITY_MODE_LABELS } from "../../config/labels.config";
import { VISIBILITY_MODES } from "../../config/workbench.config";

interface ModeSwitcherProps {
  modes: VisibilityMode[];
  value: VisibilityMode;
  onChange: (mode: VisibilityMode) => void;
  ariaLabel: string;
  disabled?: boolean;
}

function getActiveStyle(mode: VisibilityMode): string {
  switch (mode) {
    case VISIBILITY_MODES.AUTO:
      return "bg-status-auto-soft text-status-auto border-status-auto";
    case VISIBILITY_MODES.MANUAL:
      return "bg-status-manual-soft text-status-manual border-status-manual";
    case VISIBILITY_MODES.OFF:
      return "bg-status-off-soft text-status-off border-border-strong";
  }
}

export function ModeSwitcher({
  modes,
  value,
  onChange,
  ariaLabel,
  disabled = false,
}: ModeSwitcherProps): JSX.Element {
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className="inline-flex items-center rounded border border-border bg-surface-muted p-0.5"
    >
      {modes.map((mode) => {
        const isActive = mode === value;
        const tone = isActive
          ? `${getActiveStyle(mode)} font-semibold border`
          : "text-foreground-muted hover:text-foreground border border-transparent";

        return (
          <button
            key={mode}
            type="button"
            disabled={disabled}
            aria-pressed={isActive}
            onClick={() => onChange(mode)}
            className={`${tone} min-h-8 rounded px-2 text-[11px] tracking-tight transition-colors disabled:opacity-50`}
          >
            {VISIBILITY_MODE_LABELS[mode]}
          </button>
        );
      })}
    </div>
  );
}
