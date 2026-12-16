import type { JSX } from "react";
import { Search } from "lucide-react";
import type { HarnessDescriptor } from "../../api/types";
import {
  ALL_FILTER_VALUE,
  MAX_JEV_THRESHOLD,
  MIN_JEV_THRESHOLD,
} from "../../config/workbench.config";
import { formatProbability } from "../../shared/lib/formatters";

interface GraphToolbarProps {
  search: string;
  onSearchChange: (val: string) => void;
  jevThreshold: number;
  onJevThresholdChange: (val: number) => void;
  harnessId: string;
  onHarnessChange: (val: string) => void;
  harnesses: HarnessDescriptor[];
  domainTag: string;
  onDomainTagChange: (val: string) => void;
  domainTags: string[];
  onlyBrokenOrConflicts: boolean;
  onToggleBrokenOrConflicts: () => void;
  hideBuiltin: boolean;
  onToggleHideBuiltin: () => void;
}

export function GraphToolbar({
  search,
  onSearchChange,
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
}: GraphToolbarProps): JSX.Element {
  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-border bg-surface-elevated px-3 py-2">
      <div className="relative min-w-[180px] flex-1 sm:max-w-xs">
        <Search className="pointer-events-none absolute start-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-foreground-muted" />
        <input
          type="search"
          aria-label="Highlight graph nodes"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Highlight node..."
          className="min-h-9 w-full rounded-md border border-border bg-surface pe-2.5 ps-8 text-xs text-foreground"
        />
      </div>

      <label className="inline-flex min-h-9 items-center gap-2 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground">
        <span className="text-foreground-muted">Jev ≥</span>
        <input
          type="range"
          min={MIN_JEV_THRESHOLD}
          max={MAX_JEV_THRESHOLD}
          step={0.05}
          value={jevThreshold}
          onChange={(e) => onJevThresholdChange(Number(e.target.value))}
          className="w-20"
        />
        <span className="w-8 text-end font-medium tabular-nums">
          {formatProbability(jevThreshold)}
        </span>
      </label>

      <select
        aria-label="Filter by harness"
        value={harnessId}
        onChange={(e) => onHarnessChange(e.target.value)}
        className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <option value={ALL_FILTER_VALUE}>All Harnesses</option>
        {harnesses.map((h) => (
          <option key={h.id} value={h.id}>
            {h.displayName}
          </option>
        ))}
      </select>

      <select
        aria-label="Filter by domain tag"
        value={domainTag}
        onChange={(e) => onDomainTagChange(e.target.value)}
        className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <option value={ALL_FILTER_VALUE}>All Domains</option>
        {domainTags.map((tag) => (
          <option key={tag} value={tag}>
            {tag}
          </option>
        ))}
      </select>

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
