import type { JSX } from "react";
import type {
  CompatibilityStatus,
  Entity,
  HarnessDescriptor,
  VisibilityMode,
} from "@/api/types";
import { COMPATIBILITY_LABELS } from "@/config/labels.config";
import { ModeSwitcher } from "@/shared/components/ModeSwitcher";
import {
  getSupportedModes,
  resolveEffectiveMode,
} from "@/shared/lib/entity.utils";

interface InspectorPoliciesProps {
  entity: Entity;
  harnesses: HarnessDescriptor[];
  projectRoot: string;
  onModeChange: (harness: HarnessDescriptor, mode: VisibilityMode) => void;
  isUpdating: boolean;
}

function getCompatClass(status: CompatibilityStatus): string {
  switch (status) {
    case "native":
      return "bg-status-auto-soft text-status-auto";
    case "convertible":
      return "bg-status-manual-soft text-status-manual";
    case "partial":
      return "bg-status-warning-soft text-status-warning";
    case "unsupported":
      return "bg-status-danger-soft text-status-danger";
  }
}

export function InspectorPolicies({
  entity,
  harnesses,
  projectRoot,
  onModeChange,
  isUpdating,
}: InspectorPoliciesProps): JSX.Element {
  return (
    <section className="space-y-2 border-b border-border p-4">
      <h3 className="text-xs font-semibold text-foreground">
        Harness Visibility & Compatibility
      </h3>
      <div className="space-y-2">
        {harnesses.map((harness) => {
          const modes = getSupportedModes(harness, entity.kind);
          const currentMode = resolveEffectiveMode(entity, harness.id, projectRoot);
          const compat = entity.compatibility[harness.id];

          return (
            <div
              key={harness.id}
              className="rounded-md border border-border bg-surface p-2.5"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-medium text-foreground">
                    {harness.displayName}
                  </span>
                  {compat && (
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${getCompatClass(compat.status)}`}
                    >
                      {COMPATIBILITY_LABELS[compat.status]}
                    </span>
                  )}
                </div>
                {modes.length === 0 ? (
                  <span className="rounded bg-surface-muted px-2 py-1 text-[11px] text-foreground-muted">
                    Unsupported
                  </span>
                ) : (
                  <ModeSwitcher
                    modes={modes}
                    value={currentMode}
                    onChange={(mode) => onModeChange(harness, mode)}
                    ariaLabel={`${harness.displayName} mode for ${entity.canonicalName}`}
                    disabled={isUpdating}
                  />
                )}
              </div>
              {compat && compat.notes.length > 0 && (
                <ul className="mt-1.5 space-y-0.5 text-[11px] text-foreground-muted">
                  {compat.notes.map((note, index) => (
                    <li key={index}>• {note}</li>
                  ))}
                </ul>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
