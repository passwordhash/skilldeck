import type { JSX } from "react";
import { RotateCcw, Search } from "lucide-react";
import type { EntityKind, HarnessDescriptor } from "@/api/types";
import {
  ALL_FILTER_VALUE,
  MAX_JEV_THRESHOLD,
  MIN_JEV_THRESHOLD,
} from "@/config/workbench.config";
import { GraphKindMultiToggle } from "@/features/graph/GraphKindMultiToggle";
import { GraphToolbarToggles } from "@/features/graph/GraphToolbarToggles";
import { formatProbability } from "@/shared/lib/formatters";

interface GraphToolbarProps {
  search: string;
  onSearchChange: (value: string) => void;
  visibleKinds: ReadonlySet<EntityKind>;
  onToggleKind: (kind: EntityKind) => void;
  jevThreshold: number;
  onJevThresholdChange: (value: number) => void;
  harnessId: string;
  onHarnessChange: (value: string) => void;
  harnesses: HarnessDescriptor[];
  domainTag: string;
  onDomainTagChange: (value: string) => void;
  domainTags: string[];
  onlyBrokenOrConflicts: boolean;
  onToggleBrokenOrConflicts: () => void;
  hideBuiltin: boolean;
  onToggleHideBuiltin: () => void;
  onResetLayout: () => void;
}

export function GraphToolbar({
  search,
  onSearchChange,
  visibleKinds,
  onToggleKind,
  jevThreshold,
  onJevThresholdChange,
  harnessId,
  onHarnessChange,
  harnesses,
  domainTag,
  onDomainTagChange,
  domainTags,
  onlyBrokenOrConflicts,
  onToggleBrokenOrConflicts,
  hideBuiltin,
  onToggleHideBuiltin,
  onResetLayout,
}: GraphToolbarProps): JSX.Element {
  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-border bg-surface-elevated px-3 py-2">
      <div className="relative min-w-[180px] flex-1 sm:max-w-xs">
        <Search className="pointer-events-none absolute start-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-foreground-muted" />
        <input
          type="search"
          aria-label="Highlight graph nodes"
          value={search}
          onChange={(event) => onSearchChange(event.target.value)}
          placeholder="Highlight node..."
          className="min-h-9 w-full rounded-md border border-border bg-surface pe-2.5 ps-8 text-xs text-foreground"
        />
      </div>

      <GraphKindMultiToggle
        visibleKinds={visibleKinds}
        onToggleKind={onToggleKind}
      />

      <label className="inline-flex min-h-9 items-center gap-2 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground">
        <span className="text-foreground-muted">Jev ≥</span>
        <input
          type="range"
          min={MIN_JEV_THRESHOLD}
          max={MAX_JEV_THRESHOLD}
          step={0.05}
          value={jevThreshold}
          onChange={(event) => onJevThresholdChange(Number(event.target.value))}
          className="w-20"
        />
        <span className="w-8 text-end font-medium tabular-nums">
          {formatProbability(jevThreshold)}
        </span>
      </label>

      <select
        aria-label="Filter by harness"
        value={harnessId}
        onChange={(event) => onHarnessChange(event.target.value)}
        className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <option value={ALL_FILTER_VALUE}>All Harnesses</option>
        {harnesses.map((harness) => (
          <option key={harness.id} value={harness.id}>
            {harness.displayName}
          </option>
        ))}
      </select>

      <select
        aria-label="Filter by domain tag"
        value={domainTag}
        onChange={(event) => onDomainTagChange(event.target.value)}
        className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <option value={ALL_FILTER_VALUE}>All Domains</option>
        {domainTags.map((tag) => (
          <option key={tag} value={tag}>
            {tag}
          </option>
        ))}
      </select>

      <GraphToolbarToggles
        onlyBrokenOrConflicts={onlyBrokenOrConflicts}
        onToggleBrokenOrConflicts={onToggleBrokenOrConflicts}
        hideBuiltin={hideBuiltin}
        onToggleHideBuiltin={onToggleHideBuiltin}
      />

      <button
        type="button"
        onClick={onResetLayout}
        title="Reset node positions to automatic layout"
        aria-label="Reset layout"
        className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
        Reset Layout
      </button>
    </div>
  );
}
