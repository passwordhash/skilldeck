import type { JSX } from "react";
import { Search } from "lucide-react";
import type { HarnessDescriptor, SourceRoot, VisibilityMode } from "../../api/types";
import {
  ALL_FILTER_VALUE,
  MATRIX_KIND_FILTERS,
  VISIBILITY_MODES,
} from "../../config/workbench.config";
import type { MatrixKindFilter } from "../../config/workbench.config";
import { SegmentedControl } from "../../shared/components/SegmentedControl";
import type { SegmentedOption } from "../../shared/components/SegmentedControl";

interface MatrixToolbarProps {
  search: string;
  onSearchChange: (val: string) => void;
  kindFilter: MatrixKindFilter;
  onKindFilterChange: (val: MatrixKindFilter) => void;
  sourceId: string;
  onSourceChange: (val: string) => void;
  sources: SourceRoot[];
  domainTag: string;
  onDomainTagChange: (val: string) => void;
  domainTags: string[];
  onlyUnusedAuto: boolean;
  onToggleUnusedAuto: () => void;
  selectedCount: number;
  bulkHarnessId: string;
  onBulkHarnessChange: (val: string) => void;
  harnesses: HarnessDescriptor[];
  onBulkApply: (mode: VisibilityMode) => void;
  isBulkUpdating: boolean;
}

const KIND_OPTIONS: SegmentedOption<MatrixKindFilter>[] = [
  { value: MATRIX_KIND_FILTERS.ALL, label: "All" },
  { value: MATRIX_KIND_FILTERS.SKILL, label: "Skills" },
  { value: MATRIX_KIND_FILTERS.PROMPT, label: "Prompts" },
  { value: MATRIX_KIND_FILTERS.AGENT, label: "Agents" },
];

export function MatrixToolbar({
  search,
  onSearchChange,
  kindFilter,
  onKindFilterChange,
  sourceId,
  onSourceChange,
  sources,
  domainTag,
  onDomainTagChange,
  domainTags,
  onlyUnusedAuto,
  onToggleUnusedAuto,
  selectedCount,
  bulkHarnessId,
  onBulkHarnessChange,
  harnesses,
  onBulkApply,
  isBulkUpdating,
}: MatrixToolbarProps): JSX.Element {
  return (
    <div className="space-y-2 border-b border-border bg-surface-elevated px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[180px] flex-1 sm:max-w-xs">
          <Search className="pointer-events-none absolute start-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-foreground-muted" />
          <input
            type="search"
            aria-label="Search entities"
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="Search skills, prompts, agents..."
            className="min-h-9 w-full rounded-md border border-border bg-surface pe-2.5 ps-8 text-xs text-foreground"
          />
        </div>

        <SegmentedControl
          options={KIND_OPTIONS}
          value={kindFilter}
          onChange={onKindFilterChange}
          ariaLabel="Filter by entity kind"
        />

        <select
          aria-label="Filter by source"
          value={sourceId}
          onChange={(e) => onSourceChange(e.target.value)}
          className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        >
          <option value={ALL_FILTER_VALUE}>All Sources</option>
          {sources.map((s) => (
            <option key={s.id} value={s.id}>
              {s.label}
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
          aria-pressed={onlyUnusedAuto}
          onClick={onToggleUnusedAuto}
          className={`min-h-9 rounded-md border px-2.5 text-xs font-medium ${
            onlyUnusedAuto
              ? "border-status-warning bg-status-warning-soft text-status-warning"
              : "border-border bg-surface text-foreground hover:bg-surface-hover"
          }`}
        >
          Unused AUTO (0 runs)
        </button>
      </div>

      {selectedCount > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-accent bg-accent-soft px-3 py-1.5 text-xs">
          <span className="font-medium text-foreground tabular-nums">
            {selectedCount} selected
          </span>
          <select
            aria-label="Bulk target harness"
            value={bulkHarnessId}
            onChange={(e) => onBulkHarnessChange(e.target.value)}
            className="min-h-8 rounded border border-border bg-surface px-2 text-xs text-foreground"
          >
            {harnesses.map((h) => (
              <option key={h.id} value={h.id}>
                {h.displayName}
              </option>
            ))}
          </select>
          <button
            type="button"
            disabled={isBulkUpdating}
            onClick={() => onBulkApply(VISIBILITY_MODES.AUTO)}
            className="min-h-8 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-auto hover:bg-surface-hover disabled:opacity-50"
          >
            Set AUTO
          </button>
          <button
            type="button"
            disabled={isBulkUpdating}
            onClick={() => onBulkApply(VISIBILITY_MODES.MANUAL)}
            className="min-h-8 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-manual hover:bg-surface-hover disabled:opacity-50"
          >
            Set MANUAL
          </button>
          <button
            type="button"
            disabled={isBulkUpdating}
            onClick={() => onBulkApply(VISIBILITY_MODES.OFF)}
            className="min-h-8 rounded border border-border bg-surface-elevated px-2.5 text-xs font-medium text-status-off hover:bg-surface-hover disabled:opacity-50"
          >
            Set OFF
          </button>
        </div>
      )}
    </div>
  );
}
