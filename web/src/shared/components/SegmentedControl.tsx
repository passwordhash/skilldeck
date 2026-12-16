import type { JSX } from "react";

export interface SegmentedOption<T extends string> {
  value: T;
  label: string;
  badge?: number;
}

interface SegmentedControlProps<T extends string> {
  options: SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  ariaLabel: string;
  compact?: boolean;
  disabled?: boolean;
}

export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  ariaLabel,
  compact = false,
  disabled = false,
}: SegmentedControlProps<T>): JSX.Element {
  const sizeClass = compact ? "min-h-9 px-2 text-xs" : "min-h-9 px-3 text-xs";

  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className="inline-flex items-center rounded-md border border-border bg-surface-muted p-0.5"
    >
      {options.map((option) => {
        const isActive = option.value === value;
        const activeClass = isActive
          ? "bg-surface-elevated text-foreground font-medium border border-border"
          : "text-foreground-muted hover:text-foreground border border-transparent";

        return (
          <button
            key={option.value}
            type="button"
            disabled={disabled}
            onClick={() => onChange(option.value)}
            aria-pressed={isActive}
            className={`${sizeClass} ${activeClass} inline-flex items-center gap-1.5 rounded transition-colors disabled:opacity-50`}
          >
            <span>{option.label}</span>
            {option.badge !== undefined && option.badge > 0 && (
              <span className="rounded bg-status-danger-soft px-1.5 py-0.5 text-[11px] font-medium text-status-danger tabular-nums">
                {option.badge}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}
